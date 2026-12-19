# RBEditor 原生版 · 功能对照清单

基准：上游 commit `480e91ff24a8f3e486c0571395b17969807c389d`（`web-src`）。
用法：每移植完一项就把 `- [ ]` 改成 `- [x]`，并注明验证方式（单测 / 截图 diff / 手工）。随实现核对会继续细化。

## A. 窗口与外壳
- [x] 窗口标题「RB谱面编辑器」，图标 `assets/icon.ico`（多尺寸），无地址栏/无浏览器痕迹（P1）
- [x] 默认 1440×900 逻辑像素（不超过工作区 92%），居中到工作区；最小 1000×640（P1 实测 1750×1120 物理 @175% 钳制；客户区比参照版少 2 物理像素，P8 校准）
- [x] 支持自由拉伸 / 最大化 / 最小化：WM_SIZE 实时重排（P1 实测 2900×1750 拉伸、最大化 3840×2044 客户区）
- [x] PerMonitorV2 DPI 感知，按系统缩放（P1 在 168 DPI / 175% 下实测；WM_DPICHANGED 重建渲染目标）
- [ ] 关闭窗口：无未保存修改直接关；有未保存修改弹原生确认框「当前工程有未保存的修改，确定要退出吗？」，确定退出 / 取消留在窗口（P1 仅直接关闭；确认框 P7）
- [x] 纯原生进程：无 `msedgewebview2.exe` 等浏览器进程（P1 实测 0 个 webview 进程，工作集约 60–70 MB）
- [ ] 外链（Github）→ 系统默认浏览器打开
- [ ] 系统文件对话框：打开/保存工程、导入/导出 .rb（标题与过滤器）见 I 节

## B. 顶栏（MenuBar）
- [ ] 品牌 logo `assets/parts/note_red.png` 30×30
- [ ] 「文件」菜单按钮（图标 + 文字），点击展开/收起；点击菜单栏外部关闭
- [ ] 「文件」菜单项（带图标 + 快捷键提示）：
  - [ ] 新建工程 `Ctrl+N`
  - [ ] 导入 .rb 谱面… `Ctrl+O`
  - [ ] 打开工程… `Ctrl+Shift+O`
  - [ ] 保存工程 `Ctrl+S`
  - [ ] 导出 .rb 谱面… `Ctrl+E`
- [ ] 「编辑」菜单项：
  - [ ] 复制 `Ctrl+C`
  - [ ] 粘贴到播放头 `Ctrl+V`
  - [ ] 撤销 `Ctrl+Z`
  - [ ] 重做 `Ctrl+Shift+Z`
  - [ ] 歌曲信息…
  - [ ] 设置封面…
- [ ] 「编辑」菜单按钮（图标 + 文字），展开/收起、点外部关闭
- [ ] 「Github」外链按钮（图标 + 文字，title「打开 GitHub 仓库」）
- [ ] 曲名显示（load 后出现；空工程时不显示）与未保存红点 `menubar__dot`（title「有未保存的修改」）
- [ ] 难度页签 Basic / Medium / Hard（默认 Hard），切换时保存当前难度并载入目标难度（各自独立谱面 + 撤销栈）

## C. 左侧工具栏（Toolbar，宽 250px）
- [ ] 量化：11 个按钮 1/2…1/128（默认 1/16），选中态 `.is-on`
- [ ] 放置：7 个分段按钮 选择/音符/Slide/BPM 变化/反射目标/Chain/下落速度（默认「音符」），各带 tooltip 原文
- [ ] 轨道：随机轨道勾选（默认关；Slide 工具下禁用变灰）；「重新随机」按钮（按当前随机种子重新分配随机音符轨道，上排不变）
- [ ] 下落速度：分子 number 输入（1..MAX_NUM）+ `/` + 分音 select（3/4/6/8/16）；选中音符时按选中汇总显示 / 多值占位；下方提示「N 拍 · 约 X ms（BPM y）」
- [ ] 直着下落（VO）勾选（默认不勾选 = 普通入场 voFlag 2；勾选 = voFlag 0 固定轨）
- [ ] 显示：小节线 / 量化线（默认开）、用绿色虚线表示随机音符（默认开）、TOP 0123 TOP 456 TOP（默认关）
- [ ] 音量：音乐 slider 0–100（默认 100%）；打击音 slider 0–100（默认 100%）；右侧百分比文本
- [ ] 页脚缩放：`−`、百分比文本（25%–400%）、`＋`
- [ ] 所有 title 提示文案逐字一致

## D. 谱面画布（Playfield / SideTrack）
- [ ] 固定字段宽度（`FIELD_W = 2*PAD + RULER_W + 2*SIDE_W + GUTTER_W`，PAD 14 / RULER 52 / 主轨 48 / TOP 48 / TOP_GAP 0 / GUTTER 84）
- [ ] 轨列：1P 红（左）/ 2P 蓝（右）；classic 排列 = 红：TOP0 TOP1 TOP2 [gap] 0..6；蓝：0..6 [gap] TOP0 TOP1 TOP2；split 排列 = TOP0 0123 TOP1 456 TOP2
- [ ] 表头 48px：`1P · 红` / `2P · 蓝` + 静音按钮（开/关两套图标与 title）
- [ ] 表头格子：主轨编号 0–6；TOP 轨格子带 `assets/topslot.png` 图标 + 编号
- [ ] 轨道背景（红/蓝轨底色、TOP 轨样式、间隔）
- [ ] 网格线（小节 / 拍 / 量化细分）与隐藏开关（`is-nogrid`）
- [ ] 左侧小节号 ruler（# 编号随滚动）
- [ ] 波形列（GUTTER_W 84，canvas 绘制波形 + `AUDIO` 标签 + 频谱三频段着色）
- [ ] 判定线（金色横线）+ 当前时间 `00:00.000`
- [x] 普通音符（红/蓝，按轨 x、按时间 y；selected / hover / target / sim（同时押）/ top（上排）/ vo / random / plain 等状态样式）（P5 验证）
- [x] 长按音符：`long__body`、`long__head`、`long__cap`，最小高度 14（P5 验证）
- [x] Slide：多段 beam（`slide__beam`，圆头、节点处延伸 R=15）、节点箭头（左右方向判定规则）、头、尾帽（`slide__cap`）（P5 验证）
- [x] Chain：相邻成员间连线（`chainlink`，端点在可见窗口内才画）（P5 验证）
- [x] 随机音符绿色虚线环（`random-ring`）（P5 验证）
- [x] 球速标签（「显示分音」模式下的 `note__speed` / `long__speed`，由 `speedLabel` 生成）（P5 验证）
- [x] BPM 线（`bpmline` + 标签）与拖拽（P5 验证）
- [x] 反射连线（金色贝塞尔弧 + 箭头，hover 实线 `is-solid`）与创建预览线（P5 验证）
- [x] 创建预览：Slide 预览 beam、框选 `chainband`、Chain 框选 `chainband--select`（P5 验证）
- [x] 音符 hover 提示 `note-tip`（时间/轨道信息）（P5 验证）
- [ ] 底部图例 9 项：普通音符 / 反射目标 / 同时押 / 上排 / 长按 / slide / chain / BPM 变化 / 反射连线
- [ ] 底部传输条：播放/暂停按钮（▶ / ❚❚）、当前小节 `#N`、当前时间、seek range、总时长、倍速按钮（1x / 0.5x）、延迟 number 输入（step 10，单位 ms）
- [x] 滚轮滚动、Ctrl+滚轮缩放、缩放 25%–400%（`setZoom`）、缩放后布局即时重算（P5 验证）
- [ ] 性能：播放期画布 60fps；音符池化只渲染可见区间

## E. 鼠标 / 键盘交互
- [ ] 全局快捷键（`isEditableTarget` 在输入框内时让路）：
  - [ ] `Space` 播放/暂停（有音频时）
  - [ ] `Ctrl+N` 新建 / `Ctrl+O` 导入 / `Ctrl+Shift+O` 打开工程 / `Ctrl+S` 保存 / `Ctrl+E` 导出
  - [ ] `Ctrl+Z` 撤销 / `Ctrl+Shift+Z` 重做 / `Ctrl+Y` 重做
  - [ ] `Ctrl+C` 复制选中 / `Ctrl+V` 粘贴到播放头 / `Ctrl+A` 全选
  - [ ] `Delete` / `Backspace` 删除选中
  - [ ] `Escape` 取消当前操作 / 清空选择 等
  - [ ] `←` / `→` 移动播放头 200ms；`Shift+←/→` 1000ms
- [x] 工具「选择」：框选；Shift 追加选择（P5 验证）
- [x] 工具「音符」：点击放置；按住向下拖成长按（P5 验证）
- [x] 工具「Slide」：点主轨生成头 → 再点追加拐点 → 右键确认生成；非创建状态右键删节点（含头）（P5 验证）
- [x] 工具「BPM 变化」：点空白新增；拖动已有线改时间；右键删除（P5 验证）
- [x] 工具「反射目标」：先点源音符，再点目标（P5 验证）
- [x] 工具「Chain」：框选（成员必须同轨）；右键拆链（P5 验证）
- [x] 工具「下落速度」：按住音符拖动，向右/上增加、向左/下减小；每 40px 改 0.5（P5 验证）
- [x] 吸附（snap）与量化一致；网格/拍/小节计算与 `grid.ts` 一致（P5 验证）
- [x] 复制/粘贴：粘贴到播放头，生成新 id，选中新音符；链去重（长度 ≥2 才保留）（P5 验证）
- [x] 撤销/重做：按难度各自栈，最多 200 步；同 key 700ms 内拖动合并成一步（P5 验证）
- [ ] 双击 / 右键语义、拖拽边界情况逐项对照

## F. 对话框与表单
- [ ] 模态层（点遮罩关闭、✕ 关闭、Esc 行为）
- [ ] 歌曲信息：歌曲 ID（number）、最低 BPM（只读，四舍五入）、最高 BPM（只读）、曲名、曲名读音、曲名罗马字、作者名、作者读音、作者罗马字、难度 Basic/Medium/Hard（number + 1–15 建议列表，可输任意数字）；取消 / 确定
- [ ] 设置封面：点击选择图片（png/jpeg）、预览（含清除后回退）、清除、应用（未选新图时禁用）、取消
- [ ] 导出 .rb 谱面：副标题文案、校验问题列表（error 阻止导出；warn 最多显示 8 条；无问题显示「没有发现问题 ✓」）、文件名只读 `${songName}.rb`、底部提示文案、取消 / 导出（有 error 禁用）
- [ ] 自绘输入框：光标、选区、Ctrl+A/C/V/X、中文输入法（微软拼音候选窗定位）、Tab 焦点

## G. 音频与播放
- [ ] 解码音频（RB 包内 bgm）并播放；总时长显示；seek；播放/暂停
- [ ] 倍速 0.5x / 1x 切换（播放中切换行为一致）
- [ ] 延迟设置（-5000..5000 ms，step 10）影响谱面相对音频偏移；持久化
- [ ] 音乐/打击音音量实时生效；持久化
- [ ] 打击音：1P/2P 最多一侧开启；同时间多押只发一个事件；own/supplement 规则（`hitSoundEvents`）
- [ ] 正解音排程与 BGM 同一时钟采样级对齐
- [ ] 波形包络：每 10ms 一桶，2048–16384 桶，每桶最多 4096 采样，取 [min,max]
- [ ] 三频段频谱（Aurora RGBMeter：<250Hz 红 / <2kHz 绿 / 高频蓝，-3dB / +4.5dB 补偿，fftSize 1024 hop 512）
- [ ] 音频加载失败等错误提示走原生弹窗且文案一致

## H. 工程与文件格式
- [ ] 「新建工程」：重置为初始状态（空工程，BPM 150，Hard 难度等）
- [ ] 「打开工程…」(.rbproj)：读取并恢复三难度谱面、meta/info、cover（含 2x）、keyName、base、audio
- [ ] 「保存工程」(.rbproj)：与网页版 JSON 字节一致（含数字序列化、字段顺序、缩进）
- [ ] 「导入 .rb 谱面…」：解包、校验、解图/解密、载入谱面（失败提示文案一致）
- [ ] 「导出 .rb 谱面…」：校验 → 导出包（note_bas/note_med/note_har、info、bgm、artwork/artwork2x），解密后逐字节一致（固定随机种子时逐字节一致）
- [ ] 拖拽/文件选择异常、取消对话框、对话框覆盖提示（系统对话框负责）
- [ ] cover 2x 生成（`cover.ts` 缩放逻辑）与网页版一致

## I. 设置持久化（替代 localStorage，键和默认值一致）
- [ ] `rb-editor.zoom`（0.25–4，默认 1）
- [ ] `rb-editor.delay`（-5000..5000 整数，默认 0）
- [ ] `rb-editor.musicVol`（0–100，默认 100）
- [ ] `rb-editor.hitVol`（0–100，默认 100）
- [ ] `rb-editor.showRandom`（仅 "0" 为关，默认开）
- [ ] `rb-editor.splitTop`（"1" 为开，默认关）

## J. 桌面行为（已有 WebView2 版的经验直接沿用）
- [ ] 另存为对话框：`.rbproj` 标题「保存工程」/ 过滤器「RB 工程 (*.rbproj)」；`.rb` 标题「导出 .rb 谱面」/「RB 谱面 (*.rb)」
- [ ] 保存成功 toast「已保存到 …」，失败红色 toast「保存失败：…」，取消静默
- [ ] 关闭确认（见 A 节）
- [ ] 屏蔽浏览器式快捷键（无浏览器内核后自然不存在）

## P7 实现状态（2026-12-18，替代上文中尚未回填的勾选）
- 文件外壳 [x]：新建/导入/打开工程/保存/导出全部真实执行；原生文件对话框、未保存确认、原子写、命令行打开（`parity\p7\README.md`）。
- 歌曲标题与未保存圆点 [x]：真实谱包截图 `p7-import.png`、`p7-dirty.png`。
- 运输条与播放 [x]：播放/暂停、seek、倍速、延迟内联编辑、小节号、总时长；音量滑杆、1P/2P 打击音开关（`transport_click.go`，单测 + 静音 WASAPI 集成测试）。
- 音频解码与波形/频谱 [x]：异步解码接入真实引擎，真实谱包 `∞=Inftrumental=.rb` 显示时长 `01:58.803` 与全区域波形/频谱。
- 设置持久化 [x]：`%AppData%\RBEditor\settings.json`（zoom/showRandom/splitTop/musicVol/hitVol/delay）。
- 关闭确认 [x]：有未保存修改时弹「当前工程有未保存的修改，确定要退出吗？」。
- 导出校验对话框 [x]：P6 自绘列表（错误全列 / 警告最多 8 条 / 无问题 ✓ / 只读文件名 / 导出禁用）；真实包截图 `parity\p8\export-real.png`。
- 歌曲信息/设置封面 [x]：P6 完成，真实包截图 `parity\p8\song-chart.png`、`parity\p8\cover-real.png`；封面弹窗显示包内 artwork，应用按钮在未选新图时禁用。
- 弹窗遮罩 blur(3px) [x]：PrintWindow 抓屏 + 低分辨率盒式模糊近似（`internal\ui\scrim.go`），截图 `parity\p8\scrim3.png`。
- 原生文件对话框实机点击 [ ]：代码 + 单测覆盖，最终验收需人工点一次打开/保存对话框（本机自动化无法可靠点击系统对话框）。

## P8 验收状态（2026-12-18，最终产物 `build\RBEditor.exe`）
- [x] 单文件打包：6,048,768 字节，纯 Go / 无 WebView2 / 无浏览器进程；`go test` 4 包全绿，`parity/p5/scriptcheck` 47 项 PASS。
- [x] 帧基准（强制 16ms 重绘）：空工程 300 帧 avg 18.651 / p50 17.002 / p95 21.508 / max 358.612 ms；载入 3.1MB 真实谱包 400 帧 avg 19.960 / p50 18.609 / p95 22.550 / max 401.922 ms（仅换入，当前未用）。
- [x] 启动与内存：空工程 ~0.85s / 98MB；载入真实谱包 ~2.9s / 166MB（含音频解码后的波形缓存）。
- [x] 真实播放：Space 播放/暂停、时间推进、视图跟随播放头（截图 `parity\p8\play-space2.png`）。
- [x] 谱包兼容统计：1972 个 `.rb` 中 1592 可解析（含 963 明文包、627 K1/K2 加密包）；380 个 `=RBHOT=` 私有容器暂不支持（算法未公开，程序提示改用未加密同名包）。
- [ ] HTML `title` 悬停提示（35 处）未复刻；目前只有音符 hover 信息。
- [ ] 歌曲信息难度输入的 1–15 datalist 建议列表未复刻（可直接输入任意数字）。
- [ ] ~40 状态 × 2 DPI 的全量像素 diff 未执行；现有 P4/P5/P6 为关键状态抽检。

## P7.1/P7.2 谱包兼容状态（2026-12-18）
- [x] 明文包（963 个）可直接导入：`internal\rb\entry.go` + `detectEncryption`/`decodeEntry`，导出保持明文。
- [x] 官方 K1/K2 加密包行为不变（120 + 507 个）。
- [x] `.rbproj` 记住明文/加密状态（keyName 接受 `K1`/`K2`/`""`）。
- [x] 明文包 bgm 解码：`NormalizeAACElementTags` 归零非 0 element_instance_tag，抽样 5 个目录全绿；ffmpeg 交叉校验 RMS 一致。
- [x] RBHOT 私有容器（382 个）明确拒绝并提示改用未加密同名包（算法未公开，已穷举常见方案）。
- [x] RBFF v6/v7 旧布局（32 字节头 + 40 字节定长记录）：P7.3 已支持，初代 3 个包不再 0 音符；导出升级到 version 13 保证重导可用。

## P9 功能扩展状态（2026-12-18，v1.1.0）
- [x] 右侧独立一列「歌曲信息」：12 个字段（歌曲ID/曲名/曲名读音/曲名罗马字/作者名/作者读音/作者罗马字/最低BPM/最高BPM/难度Basic/Medium/Hard），BPM 只读，编辑实时写回工程并置脏；右栏可滚动、窄窗口自适应。
- [x] 「偏移补偿」从底部移到右侧栏：改名「偏移补偿」，默认 70 ms，聚焦全选、Esc 还原、范围 0–5000，底部说明「给 App 用的偏移补偿，默认 70 ms」；原底部延迟输入已删除。
- [x] 右栏「音频」卡：路径输入框回车载入（清引号 + 嗅探 `ftyp`/`OggS`/`RIFF-WAVE`，失败只提示不破坏原音频），并支持把音频/`.rb`/`.rbproj` 直接拖进窗口（`WM_DROPFILES`）；解码支持 M4A/AAC-LC、Ogg Vorbis（纯 Go `oggvorbis`）与 WAV；Ogg Opus 明确提示不支持。
- [x] 拍号分段：全曲默认 4/4（实际按谱面默认拍号），点击小节线（容差 5px，需显示网格）选中整小节并在左栏顶部弹出「拍号」卡，可改分子/分母（如 5/4、1/6），Enter/Esc 失焦、Tab 切换、实时生效并可撤销。
- [x] Ctrl+拖拽小节线拉伸：最小 20ms，按原拍号比例重算该小节的 BPM，小节内音符按比例缩放、后续内容整体平移；拖动中金色目标线，Esc 取消且不留撤销记录。
- [x] 等比缩放修复：舞台缩放由「仅横向压缩」改为 x/y 同一系数 `fs`，音符/圆环不再被压成椭圆；`fieldH=(stageH-legendH-transportH)/fs`，`fieldLocal` 同步换算。
- [x] 左栏滚动裁剪修复：出现滚动时内容裁到 footer 上沿，不再盖住底部「缩放」栏。
- [x] 单测：`features_v2_test.go`（右栏编辑与偏移、舞台自适应、拍号选改、小节拉伸、音频路径/拖拽载入、音频嗅探）+ `chart/meter_test.go`；`go test ./internal/audio ./internal/chart ./internal/rb ./internal/ui` 全绿。
- [x] 实机截图（`parity\p9\`）：`v2-baobi.png`、`v2-meter.png`（选中小节+拍号卡+footer 无遮挡）、`v2-meter54.png`、`v2-narrow.png`、`v2-uniform.png`（音符正圆）、`v2-audio-loaded2.png`（路径载入成功）、`ogg-loaded.png`（Ogg Vorbis 路径载入成功，时长 00:01.500、绿色波形）。
- [x] P9.1 音频格式：原始网页版走 `AudioContext.decodeAudioData`，在 Chromium 下支持 Ogg Vorbis/Opus；原生版现补上 **Ogg Vorbis**（纯 Go，`TestDecodeOggVorbis`/`TestLoadOggFromPath` 通过），Opus 暂不支持并明确提示。
- [x] P9.2 游戏音频类型对齐（项目文档 reflect-beat-plus-rb-format §2/§7.2/§8.4/§10、web-src/SPEC.md:157）：客户端 bgm/pre 仅支持 M4A（ftyp mp42）AAC-LC 44.1 kHz 立体声 ~128 kbps、无 edts/sgpd/sbgp、ASC `12 10`。`audio.GameAudioIssue` 按此校验（对真实包 `保庇` 的 bgm 校验通过，对 Ogg/WAV 给出中文原因）；`audio.EncodeGameM4A`（纯 Go go-aac + go-m4a，NoEdit/mp42）把外部载入的非合规音频转成该规格 M4A 存入工程（编辑器播放不变）；导出校验对将成为 bgm 的非合规音频追加 warn；`TestGameAudioIssueNonGame`/`TestEncodeGameM4AFromOgg`/`TestEncodeGameM4AMono48k`/`TestExportWarnsNonGameBgm` 通过；实机 `C:\Temp\t.ogg` 载入提示「已转为游戏 M4A」（`ogg-converted.png`）。
- [x] P9.3 常见音频拖拽自动转标准格式：新增纯 Go MP3（go-mp3 v0.3.4）与 FLAC（mewkiz/flac v1.0.14）解码；`sniffAudio` 接受 MP3（ID3/帧同步，不误判 ADTS AAC）、FLAC（`fLaC`）；`GameAudioIssue` 对 MP3/FLAC 给出明确原因；拖拽/路径载入后自动转为游戏标准 M4A（AAC-LC 44.1kHz 立体声 mp42 无 edts）存入工程。测试 `TestDecodeMP3`/`TestDecodeFLAC`/`TestCommonFormatsTranscodeToGameM4A`/`TestLoadCommonFormatsConvert` 通过；实机 `.mp3`、`.flac` 载入 toast「已转为游戏 M4A」（`mp3-converted.png`、`flac-converted.png`）。
- [x] P9.4 右侧栏「谱面 BPM」设置（v1.5.0）：歌曲信息与音频之间新增「谱面 BPM」卡，字段「初始 BPM」显示并编辑当前难度时间 0 的 BPM（`formatBpm(chart.BpmAt(BPMEvents, 0))`）；回车/失焦提交 `setInitialBpm` → `touch("rpbpm:0", true)` + `chart.UpsertBpm(BPMEvents, 0, v)`，不移动音符，最低/最高 BPM（只读派生）与舞台 BPM 线标签自动联动；Esc 取消、非法值（≤0/非数字/空/四舍五入为 0）还原；多 BPM 谱面只改时间 0 的事件；数值输入修复小数点（`textInput.insertText` 保留 `'.'`，可键入 128.5）。`TestRightPanelBpmField` 通过（默认 150、Tab 进入、180 提交联动、撤销/重做、Esc、非法输入、128.5 失焦提交、多 BPM）；`transport_p7_test.go` 点击偏移补偿前先滚到底部。实机 `v3-bpm-field.png`、`v3-bpm-128.png`。
- [x] 谱面 offset 检查（2026-12-19，v1.5.0 时）：无 UI 显示——右侧栏/播放条/舞台/弹窗/`.rbproj` 均无「谱面 offset」字段；谱面时间 0 ↔ 音频 1500 ms 为 RB 客户端固定提前量（`audio.ClientLeadMS`、`State.Lead`、`rb.clientLeadMs`），只参与音频/波形定位（`waveform.go: t = Now + State.Lead + State.Delay`）与导出时长；唯一可见可改的偏移数值是「偏移补偿」（`State.Delay`，默认 70 ms）。
- [x] P9.5（v1.6.0）：① 顶部难度页签显示并拖拽调整**难度等级 1–12**（`info.Levels`，`difftab_level.go`，每 8 px 一级、钳 1..12、< 3 px 仍算点击切难度）；② 右侧栏「歌曲信息」去掉曲名罗马字/作者罗马字/难度 Basic/Medium/Hard 5 个字段（剩 7 个），新增「**谱面 offset**」卡（每难度一份 `chart.ChartData.OffsetMS`，默认 1500 ms）：字段上**左右拖拽调值**（1 px = 1 ms，0..60000，一步撤销，拖拽中金色高亮）+ **双击文本编辑**（全选→输入→回车/失焦提交，Esc 取消）、单击不编辑；`State.Lead` 同步引擎/时长，导出 `.rb` 平移谱面时间；与既有「偏移补偿」（`State.Delay` 70 ms）是两个独立参数。实机用测试音频 `C:\Users\Public\rbtest\tone.wav`（10 s 十段不同频率）验证：拖拽 1500→1683 后音频频谱整体下移 59 px（≈183 ms），小节线/判定线不动，总时长 00:08.500→00:08.317。测试 `TestDiffTabLevelDrag`、`TestChartOffsetFieldDragAndDoubleClick`、`chart/offset_test.go`、`rb/offset_test.go` 通过；截图 `native/parity/p10/`（`v4-spectrum-shift-compare.png` 等 7 张）。
- [ ] Ctrl+拖拽小节线仅在单测中覆盖（合成输入探针不支持修饰键），未做真机端到端；`WM_DROPFILES` 真机拖拽同理，`DropFiles` 与路径输入已单测/实机通过。

