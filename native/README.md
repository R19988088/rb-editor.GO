# RBEditor 原生版（native）

纯 Go 编写的 RB 谱面编辑器桌面版，不使用任何浏览器内核 / WebView。

- 上游项目（Upstream）：<https://github.com/LingFeng-bbben/rb-editor>（网页版，React + TypeScript + Vite；本仓库是它的纯 Go 原生重写，不是 GitHub Fork）
- 谱面格式参考：<https://github.com/LingFeng-bbben/reflect-beat-plus-rb-format>
- 计划文档：`..\原生重写进度计划.md`
- 进度：**P0–P9 已完成**（P6 对话框/自绘输入/封面/导出校验，P8 帧基准、弹窗背景模糊、单文件打包与验收，P9 右侧信息栏/偏移补偿/音频拖拽/拍号分段与 Ctrl 拉伸/等比缩放修复；后续 P9.1–P9.7 见文末变更记录）。最终产物 `build\RBEditor.exe`（7,225,344 字节，无 WebView2/浏览器内核）。
  - P2 验收记录：`parity\p2\README.md`
  - P3 验收记录：`parity\p3\README.md`
  - P4 对拍与验收记录：`parity\p4\README.md`（截图 `parity\p4\01-main-default.png`、拉伸验证 `02/03`，对比脚本 `parity\p4\compare-p4.py`，截客户区工具 `parity\tools\capture-client.ps1`）
  - P5 对拍与验收记录：`parity\p5\README.md`（真实窗口交互截图 `p5-ref/p5-nat-02..05`、复现脚本 `capture-native-p5.ps1`、差异统计 `compare-p5.py`、脚本自测 `scriptcheck` 47 项 PASS）
  - P7 验收记录：`parity\p7\README.md`（真实谱包导入 `parity\p7\p7-import.png`、未保存橙点 `parity\p7\p7-dirty.png`、复现脚本 `capture-native-p7.ps1`；构建产物 `build\RBEditor-P7.exe`）
- 参照版（原 WebView2 外壳）不随本仓库提交，仅本地保留用于黄金截图/布局对拍。

## 目录

```
cmd\rbeditor\        程序入口
internal\win32\      Win32 / Direct2D / DirectWrite / WIC / IMM32 / WASAPI 的 syscall/COM 封装
internal\render\     Direct2D 渲染器、SVG 路径、图片、文字度量
internal\ui\         控件树、事件路由、自绘输入框/下拉/滑块、模态框、主题
internal\ui\playfield\  谱面画布（对应 Playfield.tsx / SideTrack.tsx）
internal\app\        应用状态机与命令分发（对应 App.tsx）
internal\chart\      纯逻辑层（placement/notes/selection/…）
internal\rb\         RB 格式层（rbff/blowfish/package/export/projFile/validate/…）
internal\audio\      音频引擎（WASAPI/解码/排程/波形/频谱）
parity\              对拍工具与黄金集
  tools\cdp.mjs          与参照版 DevTools 协议连接的库
  tools\cdp-cli.mjs      命令行 eval / shot
  capture-reference.mjs  自动遍历固定状态：截图 + 布局 JSON → golden\
  run-reference.ps1      启动参照版（开 CDP 9333）→ 采集 → 关闭
  golden\                黄金截图（*.png）与布局数据（*.layout.json）+ manifest.json
  checklist.md           功能对照清单（逐项打勾）
  styles-inventory.md    styles.css 数值清单
  fixtures\              样例工程与音频（后续补充）
```

## 常用命令

```powershell
# 重新采集参照版黄金集（会临时清空 rb-editor.* localStorage，结束后恢复）
.\parity\run-reference.ps1
```

```powershell
go build ./...
```
- 2026-12-18 P5 修复：顶部菜单可点击（文件/编辑下拉+难度页签+Github）、左侧工具栏固定统一垂直间距（卡片 8px / 行距 8px）、全区域波形/频谱绘制已接入（`parity\p5\README.md` 新增章节；新增测试 `go test ./internal/ui -run 'TestMenuBar|TestToolbarUniform|TestExpandedWave'`；验收图 `parity\p5\fix-*.png`）。
- 2026-12-18 P7：文件菜单五项占位替换为真实原生流程（新建/导入 `.rb`/打开 `.rbproj`/保存 `.rbproj`/导出 `.rb`），接入 comdlg32 原生文件对话框、异步音频解码与波形频谱、播放/暂停/seek/倍速/延迟/音量/打击音交互、歌曲标题+未保存橙点、设置持久化、关闭确认与命令行打开；产物 `build\RBEditor-P7.exe`，详见 `parity\p7\README.md`。
- 2026-12-18 P7.1/P7.2 谱包兼容：新增明文包（未加密 `.rb`）识别与读写，导入成功率 627/1972 → **1589/1972**；`=RBHOT=` 私有容器给出明确提示；修复明文包 bgm 的 AAC `element_instance_tag≠0` 导致的解码失败（解码前等价归零），抽样全绿并与 ffmpeg RMS 对齐。产物 `build\RBEditor-P7.2.exe`，详见 `parity\p7\README.md`。
- 2026-12-18 P6：歌曲信息（12 字段 + 只读 BPM）、设置封面（选图/预览/object-fit: cover/清除/应用）、导出校验（错误全列、警告最多 8 条、真实文件名、导出落盘）三个弹窗；自绘单行输入（光标/选区/Ctrl+A C V X/IME 上屏）、模态框架（遮罩点击关闭、按钮禁用态）、左栏下落速度分子输入与分音下拉；弹窗遮罩新增基于 PrintWindow 抓屏 + 盒式模糊的 `backdrop-filter: blur(3px)` 近似。\n- 2026-12-18 P8：加入隐藏帧基准（`RBE_BENCH_FRAMES`/`RBE_BENCH_OUT`）、最终单文件打包、验收报告与对照清单回填；实测空工程 300 帧 p50 17.0ms / 载入真实谱包 400 帧 p50 18.6ms（强制 16ms 重绘，受 vsync 限制），启动 0.85s / 2.9s，内存 98MB / 166MB。\n- 2026-12-18 P7.3 RBFF v6/v7 旧布局：`ParseRbff` 在 version 6/7 走 `parseRbffLegacy`（32 字节头 + 40 字节定长记录），初代 3 个「0 音符」谱包恢复为 230/506/730、240/400/560、322/596/722 个音符；导出时版本 < 12 统一升到 13，修复旧版本号导出后重新导入解析不出。产物 `build\RBEditor-P7.3.exe`，详见 `parity\p7\README.md`。
- 2026-12-18 P9（v1.1.0）：右侧独立栏显示歌曲 12 字段与音频路径；底部延迟移到右侧改名「偏移补偿」默认 70ms；音频支持拖入窗口或输入路径回车载入；全曲默认 4/4，点击小节线在左栏弹「拍号」卡可改 5/4、1/6 等分段；Ctrl+拖拽小节线拉伸并按比例重算 BPM；舞台改等比缩放（音符恢复正圆）；左栏滚动裁剪到 footer 上沿。新增 `internal/ui/rightpanel.go`、`meterui.go`、`audiofile.go`、`features_v2_test.go` 与 `internal/chart/meter.go`，全部单测通过；截图 `parity\p9\`，详见 `parity\checklist.md` P9 节与 `..\验收报告-原生版.md`。
- 2026-12-18 P9.1（v1.2.0）：音频解码新增 **Ogg Vorbis**（纯 Go `github.com/jfreymuth/oggvorbis v1.0.6`，零 cgo/零系统编解码器），`DecodeAudio` 按 `OggS` 魔数识别；Ogg Opus 给出明确不支持提示；`sniffAudio` 接受 Ogg；新增夹具 `internal/audio/testdata/tone_vorbis.ogg` 与 `TestDecodeOggVorbis`、`TestLoadOggFromPath`，并在实机用右侧栏路径输入 `C:\Temp\t.ogg` 验证成功（截图 `parity\p9\ogg-loaded.png`）。说明：网页版走浏览器 `decodeAudioData`，Chromium 下 Ogg 也能播放。
- 2026-12-18 P9.2（v1.3.0）：按项目文档对齐**游戏支持的音频类型**（reflect-beat-plus-rb-format README §2/§7.2/§8.4/§10；web-src/SPEC.md:157）：客户端 `bgm`/`pre` 只支持 M4A（ftyp 主 brand mp42，兼容 M4A/mp42/isom/ndia）内的 AAC-LC、44.1 kHz、立体声、约 128 kbps、ASC `12 10`，且不能带 edts/elst 或 sgpd/sbgp，否则报 `Audio decoder returned an empty clip`；Ogg/WAV 不是游戏格式。原生版新增 `internal/audio/game_m4a.go`：`GameAudioIssue` 按上述规格校验并给出中文原因；`EncodeGameM4A` 用已有依赖的纯 Go 编码器（`go-aac/pcm` + `go-m4a` Writer，Brand=mp42、EncoderDelay=NoEdit 不写 edts）把任意已解码 PCM（重采样到 44.1k、单声道复制立体声）转成游戏兼容 M4A。外部拖入/输入路径载入 Ogg/WAV/非 mp42 M4A 时后台自动转码，工程 `audioBytes` 存转码后的 M4A、`audioName` 改 `.m4a`，toast 显示「已载入音频：xxx（已转为游戏 M4A）」；编辑器播放仍用原始解码 PCM。导出校验在会把工程音频写成 `bgm` 且不符合规格时追加 warn。测试：`TestGameAudioIssueNonGame`、`TestEncodeGameM4AFromOgg`、`TestEncodeGameM4AMono48k`、`TestExportWarnsNonGameBgm`，`TestLoadOggFromPath`/`TestLoadAudioFromPathAndDrop` 断言转码结果合规；实机 `C:\Temp\t.ogg` 载入提示转码成功（`parity\p9\ogg-converted.png`）。
- 2026-12-19 P9.3（v1.4.0）：拖拽/路径载入**常见音频**后自动转为标准游戏 M4A。`DecodeAudio` 新增纯 Go 解码：MP3（`github.com/hajimehoshi/go-mp3 v0.3.4`，输出 16-bit 立体声 PCM）与 FLAC（`github.com/mewkiz/flac v1.0.14`，支持 8/16/24/32-bit、1–8 声道）；`sniffAudio` 识别 `fLaC`、`ID3`、MPEG 帧同步（`0xFF Ex/Fx` 且 layer 位非 0，排除 ADTS AAC `0xFFF1`）；`decodeMP3`/`decodeFLAC` 在 `internal/audio/decode_common.go`；`GameAudioIssue` 对 MP3/FLAC 给出明确“不是游戏支持的格式”原因；载入仍走 `upgradeGame` 后台转码为游戏标准 M4A（toast「已载入音频：xxx（已转为游戏 M4A）」）。新增夹具 `internal/audio/testdata/tone.mp3`、`tone.flac` 与 `TestDecodeMP3`、`TestDecodeFLAC`、`TestCommonFormatsTranscodeToGameM4A`、`TestLoadCommonFormatsConvert`；实机 `C:\Temp\t.mp3` / `C:\Temp\t.flac` 路径载入均成功转码（`parity\p9\mp3-converted.png`、`flac-converted.png`）。
- 2026-12-19 P9.4（v1.5.0）：右侧栏新增「**谱面 BPM**」卡片（位于「歌曲信息」与「音频」之间）：字段「初始 BPM」显示并可编辑**当前难度时间 0 的 BPM**（`chart.BpmAt(BPMEvents, 0)`，与舞台 BPM 线标签同一 `formatBpm` 数字格式）。回车/失焦提交：`setInitialBpm` 走 `touch("rpbpm:0", true)` 记一步撤销，再 `chart.UpsertBpm(BPMEvents, 0, v)`（round3），只改 BPM 事件不移动音符，最低/最高 BPM（只读派生）与舞台 BPM 线标签自动联动；Esc 取消、非法值（≤0 / 非数字 / 空 / 四舍五入为 0）还原为当前值；多 BPM 谱面只改时间 0 的事件。顺带修复自绘数值输入 `textInput.insertText` 丢弃小数点的问题（`accepts` 放行 `'.'` 但 `insertText` 只收数字与 `-`，导致 128.5 被粘成 1285）。新增 `rightpanel_bpm_test.go`（初始 150、Tab 进入、提交 180 联动 最低/最高 BPM、撤销/重做、Esc 取消、4 种非法输入、小数 128.5 失焦提交、多 BPM 只改时间 0）；`transport_p7_test.go` 偏移补偿点击前先滚到底部（右栏多了一张卡片）。实机截图 `parity\p9\v3-bpm-field.png`（默认）、`v3-bpm-128.png`（改成 128 后最低/最高 BPM 与舞台 BPM 线同步为 128）。
- 2026-12-19 P9.5（v1.6.0）：① 顶部难度页签显示并拖拽调整**难度等级 1–12**（`info.Levels`，`difftab_level.go`；每 8 px 一级、钳到 1..12、置 Dirty；位移 < 3 px 仍按点击切换难度；页签宽度固定按两位数预留）；② 右侧栏「歌曲信息」去掉曲名罗马字 / 作者罗马字 / 难度 Basic / 难度 Medium / 难度 Hard 5 个字段（剩 7 个字段），新增「**谱面 offset**」卡片（每难度一份：`chart.ChartData.OffsetMS`，默认 1500 ms；`offsetfield.go`：字段上**左右拖拽调数值**（1 px = 1 ms，0..60000，整次拖拽一步撤销，拖拽中标签/边框金色高亮）、**双击进入文本编辑**（全选 → 输入 → 回车/失焦提交，Esc 取消），单击不编辑；右侧既有「偏移补偿」`State.Delay` 70 ms 保持不变，二者不是同一个参数）。数据流：`State.Lead` ↔ `chart.ChartOffset(c)` → `audio.Engine.SetLead`、`Duration = AudioMS − Lead`（`refreshDuration/applyLead`），导出 `.rb` 时把谱面时间整体平移（时间 0 对齐音频 `OffsetMS`）；`chartSnapshot` 带 `OffsetMS`（撤销/切难度/存档一致）。实机加载测试音频 `C:\Users\Public\rbtest\tone.wav`（10 s、每秒一段不同频率）验证：拖拽谱面 offset 1500→1683 后音频频谱整体下移 59 px（≈183 ms），小节线 / BPM 线 / 判定线固定不动，总时长 00:08.500→00:08.317；拖拽 1500→1600、双击编辑 →1777→900 均生效。测试：`difftab_level_test.go`、`offsetfield_test.go`、`chart/offset_test.go`、`rb/offset_test.go`；实机截图 `parity\p10\`（`v4-tabs-level-drag.png`、`v4-tabs-basic2-clickmedium.png`、`v4-offset-drag-1600.png`、`v4-offset-dblclick-1777.png`、`v4-audio-offset-1500.png`、`v4-audio-offset-1683-drag.png`、`v4-spectrum-shift-compare.png`）。
- 2026-12-19 P9.6（v1.7.0）：**游戏演示模式（自动演奏）**。① 编辑器右下角新增悬浮按钮「▶ 游戏演示」（126×42，红→橙→金渐变胶囊 + 悬停高亮，`demo.go` `drawDemoButton/demoButtonRect/demoButtonHit`；toast 上移 `demoFabLift` 避开按钮）。② 点击进入整窗「游戏演示」视图（不新开窗口、不改工程数据）：1P·红 / 2P·蓝 两侧场地（7 条主轨 + 3 条 TOP 轨 + 上排金色判定线 + 主判定线），顶栏 AUTO 徽标 +「游戏演示模式 / 自动演奏 · 曲名 · 难度」+ 连击数 +「暂停 空格 / 退出 Esc」，底部进度条与快捷键提示。③ 音符沿反推的 ReflecBeatNext v1.2.0 折返轨迹 `FoldedFlight` 飞行（`x = C + (1−2C)·fold(u0 + (u1−u0)·k)`、`y = yStart + (yEnd−yStart)·k`、`k = (t−start)/(hit−start)`，`C=0.05625`、主轨 7 中心 `(6+7k)/54`、TOP 3 中心 `0.11/0.5/0.89`；发射轨 x0 与折返 lane 由 `SplitMix64(chart+0x60)` 确定性抽取；见 `..\轨道算法-反推-v1.2.0.md` §4/§6/§7），普通/同押/上排/长按光柱/slide 金色光带与节点光球分型绘制，带三段渐隐拖尾；到点自动命中（JUST 环 + 浮字 + 连击 pop），跑完弹「演奏完成」卡片。④ 时钟：有音频以 `engine.NowMS()` 为准并同步播放 BGM + 打击音（固定 1x，音量/延迟/offset/打击音开关沿用设置）；无音频或 BGM 比谱面短（引擎 `Playing=false` 冻结）时切墙钟跑完剩余谱面。⑤ 交互：空格暂停/继续（遮罩「已暂停」，续播 `Seek(d.now)+Play`）、R /「再看一遍」重播（重新起播音频）、Esc /「返回编辑器」退出并还原引擎与播放头（`State.Now=savedNow`）。新增 `demo_test.go`（`TestDemoFoldedFlight`、`TestDemoButtonEntersAndAutoplays`、`TestDemoEnterDoesNotLeakToEditor`、`TestDemoBuildDeterministic`）；实机截图 `parity\p11\`（`01-editor.png`、`02-editor-hover.png`、`03-demo-1.3s.png`、`04-demo-2.6s.png`、`05-demo-long-hold.png`、`06-demo-slide-red.png`、`07-demo-slide-blue.png`、`08-demo-long-hold2.png`、`09-demo-finished.png`、`10-demo-replay.png`、`11-back-editor.png`、`12-paused.png`、`13-esc-back.png`）。
- 2026-12-19 P9.7（v1.8.0）：**游戏演示模式按 `.so` 反推修正 5 处**（详见 `..\轨道算法-反推-v1.2.0.md` §11）。① **Viewport**：复刻 `rbcore::makeViewport(FullScreen)`（`unit=min(w/640,h/1024)`、`boxW=640u`、runway=722u、主判定线距 box 边 151u、`courtToScreen` 正尺度），`demo.go` 新增 `demoCourtView`（`makeDemoCourtView/pt/xAt/lineY/runX/runY/valid`），场地 / 轨道 / 音符 / 拖尾 / 光带 / 特效全部走 court 坐标→屏幕映射。② **双人上下分屏**：红蓝都有音符（`demoState.two`）时上 = 2P 蓝（180° 镜像：判定线在顶边、音符朝上飞、x 反向）、下 = 1P 红（正向：判定线在底边）；只有一侧有音符时单块正向场地（`demoState.hasRed/hasBlue`）。③ **TOP 绿球**：按 `prepareTrajectory` kind==2，`x0=x1=TOP 轨中心(0.11/0.5/0.89)`、`lane=0` 直落、`yEnd=1−199/722`，落到上排金线口袋；不再随机斜飞、不消耗 SplitMix64。④ **长按连续光带**：`.so` 语义为同一条 FoldedFlight 上相隔 `longMs` 的头尾两点——`drawDemoHoldBeam` 取 `k∈[k(t−longMs), min(k(t),1)]` 的折线（`demoHoldPoints` 显式插入 `u` 整数处的折返拐点），三段叠加（外发光 / 主体 / 白芯线）尾淡头浓 + 尾珠 0.74×；命中后头钉判定点、尾滑到 `t=hit+longMs`「两半合一」；去掉原缩水假光柱。⑤ 播放目标 / 同时押改由 `State.Links`（`To`）判定 `noteAsset(n, isTarget)`。新增测试 `TestDemoViewportTwoPlayer`、`TestDemoTopPuckStraight`、`TestDemoHoldBeam`；`demoLayoutAt(c, twoPlayer)` 新签名并适配原有测试。实机截图 `parity\p12\`（`01..13`：上下分屏 / 镜像方向 / 绿球直落 / 长按光带弯折 / 暂停 / 完成卡片 / 重播 / 退出）。

- 2026-12-19 P9.8（v1.9.0）：**演示模式「角度」继续按 `.so` + APK 内 `y1.y0.a()` 转换器反推修正**（详见 `..\轨道算法-反推-v1.2.0.md` §12，取代 §7.2 的猜测）。① **折返墙内缩 C 不是常数**：`JudgeEngine` ctor 按设置 `mode`（0/1/2）与 `v`（420..720）取三档线性系数 `t=clamp01((v−420)/300)`（.rodata 原值：mode0 `0.057432432432432436−0.016807432432432434·t` 下限 0.040625；mode1 `0.06756756756756757−0.01913006756756757·t` 下限 0.0484375；mode2 `0.08108108108108109−0.024831081081081084·t` 下限 0.05625）；`demo.go` 新增 `demoCurveFor(mode,v)`，默认 mode 0 / v 420（`engine+0xd18` 初值）→ `demoCurve=0.057432432432432436`（原写死 0.05625 只是 mode2 下限）。② **绿球（TOP）有了角度**：转换器对 `isTop && 固定轨` 的音符给 `spawnX = 0.5`、`bounces = 0`，`.so` 里 `kind==2 → x1 = topLaneCenters[topLane]`（0.11/0.5/0.89）、`yEnd = 1−199/722` —— 绿球从正中（0.5, yStart）斜飞到自己那条 TOP 轨（左斜/直落/右斜）。③ **主轨普通音符不再折返**：转换器只有 `kind=="long"` 且主轨固定轨、组索引≠0、距最近命中时刻（同侧去重升序时刻表）≥180ms 才抽 `lane = coerceIn((int)(rng.nextDouble()*3),0,2)` → `−1/0/+1`，其它一律 `bounces=0`；`x0` 仍为随机主轨中心（每个音符先掷一次 `[0..6]` 抽签，按谱面原始顺序遍历）。④ **slide（isVertical）**：`x0 = x1`、`lane = 0` 垂直直落（转换器 `y0.l`：C0 kind 2/3/4 → true）。⑤ `demoRng` 新增 `float()`（高 53 位）；`buildDemo` 去掉按时间排序（改按谱面原始顺序抽签）、新增同侧命中时刻 `marks/gapAt`。测试：`TestDemoTopPuckFromCenter`（绿球 x0=0.5、三轨中点左斜/直落/右斜）、`TestDemoCurveFromSo`（三档 C 端点与中点）、`TestDemoBouncesByKind`（普通 lane=0、稀疏长按可折返、gap<180ms 不折返）替换 `TestDemoTopPuckStraight`；`go test ./internal/audio/ ./internal/chart/ ./internal/rb/ ./internal/ui/ -count=1` 全绿、`go vet ./internal/ui/` 无输出；`native\build\RBEditor.exe` 7,227,904 字节；实机截图 `parity\p12\01..13`（绿球斜飞 / 长按折返光带 / 上下分屏）。§12.6 诚实标注未坐实项：设置 mode/v 实际传值、`w.a` 随机数实现与种子、组缓存（同组共享 spawnX）、`v39`/topLane 左右镜像映射、转换器冲突分析。
