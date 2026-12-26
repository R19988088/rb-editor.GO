# SDL3 跨平台迁移计划（RBEditor 演奏模式）

目标：Windows / Android / iOS 共用同一份 Go 核心逻辑和同一套 SDL3 平台层；优先保证**最低输入延迟、低音频延迟和高帧率**。iOS 不上 App Store，使用开发签名/AltStore 安装。

## 当前状态（v3.82）

- 纯 Go 业务层：`internal/rb`（谱面解析/编码）、`internal/chart`、`internal/ui` 的选曲/演奏状态机与判定/计分。
- Windows 平台层：`internal/win32`（窗口/消息/输入）、`internal/render`（D3D11/D2D）、`internal/audio/wasapi_windows.go`。
- 阶段 0 探针已完成：`cmd/sdl3probe` 用 SDL3 创建 768×1360 窗口（D3D11 渲染器），180 帧平均 present 16.4ms / p95 17.3ms / p99 17.6ms；600 张非旋转贴图同样稳定 16.4ms。**发现：`SDL_RenderTextureRotated` 逐张调用会打断批次（600 张旋转贴图 p95 升到 46ms），因此旋转/任意四边形绘制必须改用 `SDL_RenderGeometry` 统一批量提交，不能直接调用 rotated/texture 分开画。** SDL3 动态库通过 `scripts/fetch_sdl3.ps1` 下载到 `third_party/sdl3/win64/SDL3.dll`（不入库）。

## 目标架构

```
cmd/rbeditor           入口：桌面用 SDL3 窗口；Android/iOS 用各自的 SDL_main 入口
internal/platform      平台无关接口：Window / Event / Input / Renderer / AudioOutput / Clock
  ├─ sdl3              SDL3 实现（Linux/Windows/macOS 用 purego；Android/iOS 用 cgo 静态链接 SDL3）
  └─ win32 (legacy)    旧 D3D11/WASAPI 后端，迁移期间保留
internal/render        canvas 绘制指令 API 不直接依赖 D3D；后端实现可替换
internal/audio         解码/混音核心保持纯 Go；输出用平台回调（WASAPI/AAudio/CoreAudio）
internal/ui            canvas/UI/演奏逻辑，继续跨平台复用
```

### 低延迟关键约束

- 判定使用输入事件时间戳（Android `MotionEvent` / iOS `UITouch.timestamp`）映射到音频硬件时钟，不用画面帧到达时间。
- 音频输出在独立高优先级线程，回调内不调用 Go、不分配内存；游戏线程通过无锁环形队列投递打击音事件。
- 渲染指令每帧批量提交；保持图集预烘焙、字形缓存、避免每帧新建纹理。
- Android：AAudio 低延迟模式，目标缓冲 128–192 帧；GameActivity + 沉浸式。
- iOS：CoreAudio RemoteIO，目标缓冲 64–128 帧；开启 ProMotion 120Hz（`CADisableMinimumFrameDurationOnPhone`）、禁用边缘手势延迟。
- Windows：WASAPI 低延迟；SDL3 走 D3D11 渲染。

## 阶段进展（2026-12-26）

### 阶段 1：渲染接口抽象（已完成）
- 新增跨平台 `internal/render/types.go`：公共类型（Rect/Color/Stop/TextStyle/字体族名/线帽虚线常量）、`Path` 接口与 `render.Backend` 接口。原 Direct2D `Renderer` 完整实现 `Backend`，`d2dPath` 实现 `Path`。
- `internal/ui` 中 `App.r`、`canvas.r`、`DrawLauncher`、`demoInstallClearBg` 全部改为依赖 `render.Backend`；`svg.go` 路径参数改为 `render.Path`。旧 `cmd/rbeditor`（D3D11/D2D）构建与 `go test ./internal/render/...` 通过。

### 阶段 2：SDL3 渲染后端（已完成 MVP，可跑真实选曲界面）
- 新增 `internal/render/sdl3` 包（`renderer.go` / `path.go` / `text.go`）：
  - 统一顶点批处理：所有图元变换到物理像素后通过 `SDL_RenderGeometry` 提交，连续同纹理/同混合模式合并批次；实心/渐变/圆角/椭圆/路径全部网格化进同一批次，不使用 `SDL_RenderTextureRotated`。
  - 文字：内嵌文渊宋体 / 江城圆体 TTF 用 `x/image/font/opentype` 纯 Go 光栅化，字形存入 2048² RGBA 图集并懒加载；自动回落另一款内嵌字体；支持对齐、VAlign、换行、裁剪、Measure。三端字形与度量一致，不再依赖 DirectWrite/GDI。
  - 图片：`AddImage` 只解码存 RGBA，首次绘制/`Prewarm`+`WarmStep` 才上传纹理；`PutImage`/`PutImagePremultipliedBGRA` 走 Streaming 纹理更新。渐变、圆角矩形、椭圆、描边环、径向/椭圆径向渐变、虚线、变换矩阵、裁剪栈、加色混合开关、路径耳切填充与圆角描边均已实现。
- 新增 `cmd/sdl3app` 过渡验证入口：SDK 窗口 + 同一份 `ui.App`/`ui.DrawLauncher`，支持 `-screen launcher|select|editor|testcard`、`-force96`、`-shot`/`-shotframe` 截图与帧时间统计。
- 实测（Windows，SDL3 3.4.0，D3D11 renderer）：
  - `sdl3app.exe -screen select -force96 -frames 100 -w 768 -h 1360`：真实悠久选曲界面完整渲染（封面、曲名/艺术家、难度徽章、等级条、底栏、顶部框体文字全部正确）。97 帧 avg 19.36ms / p50 16.48ms / p95 17.70ms / p99 28.41ms / max 301ms（首帧大量图片解码上传；后续需图集化/预上传消除启动与切屏尖峰）。
  - 启动弹窗与自检卡截图验证通过（圆角、渐变、椭圆、径向光晕、路径、中英日混排文字、换行均正常）。
  - 演奏模式烟测通过：`sdl3app.exe -screen select -playdemo -force96 -frames 320` 自动按两次 Enter 经 GMVS 进入「Diamond Dust」BASIC 演奏，音符/目标/判定特效/连击/分数/玩家框体全部渲染。317 帧 avg 18.41ms / p50 16.54ms / p95 17.96ms / p99 58.68ms（偶发一次）/ max 247ms（首帧资源上传）。
  - 修复：SDL_RenderGeometry 带纹理时使用纹理自身混合模式；`SetAdditive` 现在会切换纹理 BlendModeAdd，官方黑底 RGB 特效帧（GMVS 按钮光效、演奏光晕/shader）不再出现黑色方块。
- 待完成（阶段 2 剩余）：
  - 用 SDL3 后端跑演奏模式（音符/判定/特效/音频同步）并做逐屏视觉对比与 900 帧性能验收；当前仍是 60fps vsync 绑定，p99 偶发 28ms 来自逐纹理切换与首帧上传，后续做运行时纹理图集 + 预上传/缓存路径三角化。
  - 输入层抽象：把 `ui` 的 Win32 VK/修饰键/IME/文件拖放依赖抽到平台接口；当前 `sdl3app` 已映射鼠标/键盘/文本/拖放，但编辑器文件对话框、剪贴板、IME 组合输入仍走旧 Win32 实现。
  - 把正式入口切到 SDL3（保留旧 D3D 后端可用），再进入阶段 3 音频与阶段 4 移动端。

## 分阶段实施

1. **阶段 1：平台接口抽象**（渲染部分完成；窗口/事件接口待抽）
   - 把 `render.Renderer` 的公开方法抽成接口/门面，先把输出尺寸、DPI、绘制矩形/图集/文字/裁剪/变换等能力与 D3D 解耦。
   - 把 Win32 窗口/事件循环抽成平台无关事件（鼠标/触摸/键盘/字符/滚轮/窗口尺寸/关闭）。
2. **阶段 2：SDL3 Windows 后端**（渲染 MVP 完成，演奏与正式入口切换待做）
   - 实现 SDL3 渲染后端（纹理图集、批量矩形/圆角/渐变/裁剪/变换、文字字形缓存、加色混合），与当前 D3D11 版逐屏对比截图和帧时间。
   - `main` 支持 `-tags sdl3` 切换到 SDL3 窗口，先跑游戏窗口（选曲 + 悠久演奏），再迁移编辑器。
3. **阶段 3：低延迟音频层**
   - 抽出统一音频输出接口；Windows 先接 SDL3 音频（或保留 WASAPI），再实现 Android AAudio 与 iOS CoreAudio 输出线程。
   - 加入输入时间戳 → 音频时钟换算。
4. **阶段 4：移动端打包**
   - Android：cgo + NDK 静态链接 SDL3，GameActivity 壳，签名 APK/AAB。
   - iOS：cgo + Xcode 工程，开发证书/AltStore 安装（不需要上架）。
   - 触摸多指、安全区、刘海、768×1360 等比适配，120Hz 帧率与发热测试。

## 验证指标

- 帧时间：演奏 900 帧 p99 不高于当前 D3D11 版，无 40ms+ 尖峰。
- 输入延迟：触摸事件时间戳到判定处理 < 1 帧；音频输出延迟 Android ≤ ~15ms、iOS ≤ ~8ms。
- 画面一致性：同一谱面关键帧与 D3D11 版对比，音符位置/透明度/文字一致。
- 性能：包体/内存/纹理内存可接受，低端机稳定 60fps。
### 阶段 2 性能优化：运行时统一图集（2026-12-26 完成）
- 新增 `internal/render/sdl3/atlas.go`：把静态小图/中等图（单边 ≤1024）、全部字形与纯白采样点打包进统一 4096² RGBA 纹理页（天空线 bottom-left 打包），纯色/渐变几何体也改为采样图集页 0 的白色像素，与字形/图片共享纹理。图集页不常驻 CPU 像素副本（只保留可复用的最大单块暂存缓冲）。
- 实测（`sdl3app -screen select -playdemo -force96 -novsync -frames 320`）：
  - 优化前（每图一纹理 + 独立字形图集）：39160 flush / 320 帧（122/帧），纹理切换 38410。
  - 图集 2048² 三页：约 12369 flush / 320 帧，仍受多页交替影响。
  - 图集 4096² 单页：7326 flush / 320 帧（约 23/帧），纹理切换 5008（剩余切换主要来自加色混合状态切换与少量动态流式纹理）。
  - 演奏稳态 CPU probe：`RenderPresent` 在关闭垂直同步后仍被 DWM 节流到约 6.5ms/帧；实际 `ui.App.Render` 约 2.2ms/帧（617 帧 profile），首帧 187–227ms 为 PNG 解码 + 音频解码 + 首次图集上传的加载期一次性开销。p99 已从 58ms 降到 ~18ms（vsync 开启，p50 16.6ms）。
- 注意：4096² RGBA 纹理页占约 64MB 显存；移动端阶段将按设备最大纹理尺寸/显存预算切换为 2048 或自适应尺寸。

### 阶段 3：SDL3 统一低延迟音频（桌面完成，移动端待接入）
- `internal/audio` 抽出 `outputDevice` 接口（`start/stop`）：Windows `NewEngine` 继续使用原 WASAPI 共享模式；新增跨平台 `NewEngineSDL()`，通过 SDL3 `OpenAudioDeviceStream` 输出 48kHz 浮点立体声，回调中直接调用共用 Go 混音器，SDL 自动完成设备原生格式/采样率转换。设备缓冲请求 256 帧（48kHz 约 5.3ms），后端不支持时自动回退 512 帧。
- `cmd/sdl3app` 已切换 `audio.NewEngineSDL()`：实测设备打开 48000Hz 无错误，回调持续产出真实时钟（276000 帧 / 5.74s ≈ 48000Hz），选曲 BGM 与演奏音效走同一 SDL3 音频路径。`go test ./internal/audio`、`./internal/render/...` 与旧 `cmd/rbeditor` 编译均通过。
- 移动端：Android 由 SDL3 后端走 AAudio/Oboe，iOS 走 CoreAudio；当前 purego 不支持移动端，阶段 4 改用 cgo 静态链接 SDL3 时复用同一 `NewEngineSDL()`/混音器接口（`device_stub.go` 暂为移动端占位）。

### 阶段 3.5：输入/宿主平台抽象与演奏卡顿修复（2026-12-26）
- 新增 `internal/platform`（Windows 委托 `internal/win32`，其它平台提供占位/系统默认实现），`internal/ui` 的 14 个非测试文件移除对 `win32` 的直接依赖；Windows 构建与 `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0` 交叉编译 `./internal/ui`、`./cmd/sdl3app` 均通过。
- `cmd/sdl3app`：
  - 启动页可直接交互（实测命中“开始游戏/编辑谱面”后延迟创建 `ui.App` 并初始化 SDL3 音频引擎；进入选曲自动调整为 768×1360 并居中）。
  - 接入 SDL3 文本输入（`StartTextInput` / 每帧按 `App.CaretRect()` 更新 `SetTextInputArea`）以及 SDL 宿主钩子（剪贴板读取、原生消息框）。
- 演奏性能修复：
  - 发现 `demoPrebakeStep` 在 `demo.active` 期间仍继续按帧烘焙，单个大精灵的 CPU 烘焙超过帧预算，导致演奏开场阶段连续卡顿（实测 105 个 >20ms 慢帧）；改为演奏进行中不启动新烘焙，仅保留选曲/编辑器空闲帧预烘焙与预热。
  - 复测（400 帧，含选曲→演奏）：关闭 vsync 时 avg 8.44ms / p50 8.32ms / p95 8.89ms / p99 11.21ms / max 33.19ms（仅 3 个 >20ms 慢帧，修复前同条件 18 个、p99 34ms）；开启 vsync 时 avg 16.69ms / p50 16.64ms / p95 17.64ms / p99 20.65ms / max 44.62ms，纹理上传总耗时从约 539ms 降至约 179ms。
  - `go test ./internal/render/...`、`go test ./internal/audio`、旧 `cmd/rbeditor` 编译均通过。
- 触摸输入：SDL3 入口接入 `EventFingerDown/Motion/Up/Canceled`，将单指触摸映射为 UI 主指针并关闭触摸合成鼠标，启动页与选曲/编辑器可直接触控操作（多指演奏输入待阶段 4 与真实安卓/iOS 打包时接入）。

### 阶段 4：Android 构建链（2026-12-26 起步）
- 依赖修补：`native/thirdparty/purego-sdl3` 为 purego-sdl3 本地 fork（go.mod `replace`），在 `sdl/init.go` 增加 `android -> libSDL3.so` 动态加载分支；桌面构建与 macOS 交叉编译保持通过。
- Go 入口改造：
  - `cmd/sdl3app/main.go` 抽为 `run(argv) int`；Android 下 `main()` 阻塞保持 Go 运行时，由 `cmd/sdl3app/android_main.go` 导出 `SDL_main` 在 SDLActivity 的 SDLThread 上执行（`runtime.LockOSThread`），默认 `-screen select -frames 0` 直接进选曲。
  - 以 `GOOS=android GOARCH=arm64 CGO_ENABLED=1 go build -buildmode=c-shared` 产出 `libmain.so`（NEEDED 仅 libc/libdl/liblog；已验证导出符号 `SDL_main`）。
  - Android 音频启用 SDL3 路径（`device_sdl3.go` 与默认提供器放开 android，`device_stub.go` 仅保留 ios/js/wasip1）。
  - Android 启动设置 `HOME=SDL_GetPrefPath` 落应用私有目录；曲库目录按 `/sdcard/rb` → `/storage/emulated/0/rb` → `Android/data/com.rbeditor.sdl/files/rb` 顺序探测可读目录，最后自动创建应用外部回退目录。
- Android 工程与打包：
  - `native/android/` 包含 SDL3 官方 Android Java 壳（`org.libsdl.app.SDLActivity` 等）、图标/主题资源与定制清单（包名 `com.rbeditor.sdl`、竖屏、MANAGE_EXTERNAL_STORAGE / READ_EXTERNAL_STORAGE(max 32)）。
  - `native/scripts/build_android_apk.ps1`：无需 Gradle/AndroidX，自动用 NDK CMake 构建 SDL3（16KB 页对齐链接参数）、Go c-shared、aapt2/javac/d8/zipalign/apksigner 打包签名；输出 `native/build/android/RBEditor-android-<abi>.apk`（当前已产出 arm64-v8a 与 x86_64）。`native/third_party/`、`native/build/` 与 debug.keystore 均不入库。
- 真机验证（Xiaomi 24031PN0DC / Android 17 / arm64-v8a，无线 adb `192.168.2.170:45535`）：
  - `RBEditor-android-arm64-v8a.apk` 安装启动成功，选曲界面正常渲染，单指触摸可选曲并进入演奏；演奏画面、连按音符、长按、分数与 AAudio 48kHz 立体声音频（piid 5175，48000Hz stereo）均正常。
  - 授予所有文件访问权限后自动扫描 `/sdcard/rb` 共 79 首曲目，封面/标题/难度卡片正常；模拟器因本机缺 hypervisor 驱动无法启动，x86_64 APK 仅完成构建与签名校验。
- 首次启动与曲库回退（真机实测）：
  - 新增 `native/android/java/com/rbeditor/sdl/MainActivity.java`（继承 `SDLActivity`，清单改为 `com.rbeditor.sdl.MainActivity`）：`onCreate` 先 `mkdirs()` 创建应用外部回退目录 `Android/data/com.rbeditor.sdl/files/rb`；首帧渲染后（`onResume` 延迟 1.2s）若尚未获得所有文件访问权限，用 `SharedPreferences asked_storage` 只弹一次 `ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION`（避免在 `onCreate` 抢先跳转导致返回时表面未就绪黑屏）；使用 `WindowInsetsController` 隐藏状态栏/导航栏并启用滑动临时呼出。
  - `internal/ui/select.go` 暴露 `App.SelectFolderPath(dir)`：复用正常选目录的 `root` 设置、`startSelectScan()` 与设置保存流程。
  - `cmd/sdl3app/main.go`：`androidPickSongDir()` 按 `/sdcard/rb`、`/storage/emulated/0/rb`、应用外部回退目录顺序探测可读目录，全部不可读时创建回退目录；`PickFolderDialog` 的 Android 钩子返回该目录；主循环每 700ms 轮询一次（并保留 `EventWindowFocusGained` 路径），发现 `/sdcard/rb` 变为可读（用户授权返回前台）就自动调用 `SelectFolderPath("/sdcard/rb")` 重新扫描 79 首曲库。
  - 真机验证：无权限首次启动自动弹出系统“所有文件访问权限”页；授权返回后自动切换 `/sdcard/rb` 并扫出 79 首；拒绝权限时回退目录可用（0 首空库可进入选曲界面，授权后无需重启即可自动切换）；系统状态栏/导航栏已隐藏（20:9 屏上下为系统圆角留白）。
