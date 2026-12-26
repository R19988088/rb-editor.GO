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

## 分阶段实施

1. **阶段 1：平台接口抽象**
   - 把 `render.Renderer` 的公开方法抽成接口/门面，先把输出尺寸、DPI、绘制矩形/图集/文字/裁剪/变换等能力与 D3D 解耦。
   - 把 Win32 窗口/事件循环抽成平台无关事件（鼠标/触摸/键盘/字符/滚轮/窗口尺寸/关闭）。
2. **阶段 2：SDL3 Windows 后端**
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