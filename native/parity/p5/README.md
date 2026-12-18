# P5 画布与编辑 · 验收记录

范围：谱面画布音符/长按/Slide/Chain/随机环/球速/BPM 线/反射连线/创建预览/悬停提示渲染，7 种放置工具，选择/框选/剪贴板/撤销重做与全局编辑快捷键，滚轮滚动与 Ctrl+滚轮缩放。

产物：`build\RBEditor-P5.exe`（纯 Go，无 WebView2/浏览器内核）。

## 复现命令

```powershell
Set-Location 'E:\000 app\RB_editer\native'
go build ./...
go vet ./internal/...
go test ./internal/audio/ ./internal/chart/ ./internal/rb/ -count=1
go build -trimpath -ldflags '-H=windowsgui -s -w' -o .\build\RBEditor-P5.exe .\cmd\rbeditor

# 脚本化交互自测（含布局几何 / 7 种工具 / 选择 / 剪贴板 / 撤销重做 / 快捷键）
go run ./parity/p5/scriptcheck            # 末尾输出 ALL P5 SCRIPTED INTERACTIONS PASSED（47 项 PASS）
go run ./parity/p5/scriptcheck --geom     # 打印当前窗口布局几何

# 真实窗口注入复现：输出 p5-nat-02..05 四张截图（先 resize 到 2498x1521 再 PostMessage）
.\parity\p5\capture-native-p5.ps1
python .\parity\p5\compare-p5.py
```

## 真实窗口交互与参照版对拍

- 客户区 `2498×1521` 物理 @175% DPI。原生视口按物理换算为 `1427.43×869.14` CSS；参照版（WebView2）上报 `1428×870` CSS（宽 +0.57、高 +0.86 CSS，约 1 CSS px ≈ 2 物理像素的竖直基线差）。
- 参照版 DOM 证据（`reference-interact.mjs`，通过 CDP 在真实页面操作）：
  - `field=[276.714,46,1124,746.571]`，`PxPerMs=76/(60000/175)=0.2216667`。
  - 1P 主轨 0 单击约 800ms：生成 `note note--red note--vo`，rect `[492.71,535.66,36,36]`。
  - 1P 主轨 1 由 1000ms 拖到 1400ms：拖动中实时变 `long long--red`，rect `[540.71,420.66,36,88.66]`（`longTime=400ms`）。
  - 切「选择」后点普通音符：class 变 `... note--selected`，长按 rect 不变。
- 原生按同一坐标/时序注入窗口消息，结果：
  - 普通音符中心 `(510.714,553.667)`、rect `[492.714,535.667,36,36]`；长按 rect `[540.714,420.667,36,88.667]`；与参照差值仅为上述 `(+0.286,+0.993)` CSS 的视口取整基线差。
  - `p5-ref-02-note-long.png` vs `p5-nat-02-note-long.png`、`p5-ref-03-selected.png` vs `p5-nat-03-selected.png`：音符区域（320×350）按 ±4px 搜索最优平移，均为 `dy=-2px(physical)`；均值差 3.83 / 5.12，灰度差 ≤1 占 82.4% / 75.3%。
- 选中描边：参照 CSS 为 `.note--selected { outline: 2px solid rgba(120,210,255,.95); outline-offset: 1px; filter: drop-shadow(0 0 6px rgba(90,190,255,.6)); }`，即外扩 3 CSS px 的直角方框 + 蓝色辉光。原生 `drawSelectionOutline` 用 `width 1.75`（Chromium 175% 下 2px outline 约 3 物理像素）与 4 层外扩方框 `{0.20,0.15,0.10,0.06}` 近似辉光。像素采样（右边缘一行）：参照 `[116,203,247]×2` 后接辉光 `~(47,70,87)`，原生 `[116,201,244]×2` 后接 `~(45,68,85)`，形状/厚度/辉光量级一致。
- 撤销/重做（真实键盘 `keybd_event(VK_CONTROL)+WM_KEYDOWN Z/Y`）：选中后 Ctrl+Z，差异包围盒正好是长按区域 `(946,704,1010,923)`（长按消失，与上游一致仅恢复谱面快照、不清 Selected）；Ctrl+Y 后长按恢复，与选中态仅剩 `(87,848,349,849)` 一条 1 物理像素重绘误差线。

## 文件索引

| 文件 | 说明 |
| --- | --- |
| `01-default.png` | 默认状态，与 P4 黄金默认逐像素一致 |
| `p5-ref-02-note-long.png` / `p5-nat-02-note-long.png` | 参照版 / 原生版：普通音符 + 400ms 长按 |
| `p5-ref-03-selected.png` / `p5-nat-03-selected.png` | 参照版 / 原生版：选择工具选中普通音符（蓝色直角方框） |
| `p5-nat-04-undo.png` / `p5-nat-05-redo.png` | 原生版 Ctrl+Z 撤销 / Ctrl+Y 重做 |
| `reference-interact.mjs` | 参照版 DOM 交互与证据采集脚本（需参照版带 CDP 9333） |
| `capture-native-p5.ps1` | 原生真实窗口注入复现脚本（产出 p5-nat-02..05） |
| `compare-p5.py` | 区域差异统计与交互差异包围盒脚本 |
| `scriptcheck/main.go` | 无窗口脚本化交互自测（47 项 PASS，`--geom` 打印几何） |

## 已知差异与留待后续阶段

- 参照 WebView2 与原生视口小数取整差（0.57×0.86 CSS）导致整体约 2 物理像素竖直偏移；属于窗口尺寸/DPR 基线差，不是绘制逻辑偏差，P8 统一校准。
- 工具栏「下落速度」分子/分母输入、音量滑杆、侧轨静音按钮、底部传输条（播放/暂停、seek、倍速、延迟）以及 `Space` 播放快捷键尚未接线，分别归 P6（自绘输入控件/对话框）与 P7（播放/外壳全链路）。
- `Ctrl+N/O/S/E` 等文件级快捷键与工程对话框归 P7。
- 音符池化与播放期 60fps 性能验证归 P8。
## 2026-12-18 修复：顶栏点击 / 工具栏垂直间距 / 全区域频谱曲线

### 1) 顶部菜单栏可点击

- `internal/ui/menubar.go` 改为与 `menuBarGeom`（`menubar_click.go`）共享同一份绘制/命中几何；文件、编辑按钮可展开/切换下拉面板，面板在菜单栏之后绘制并盖在舞台之上。
- 下拉面板按上游 `MenuBar.tsx` 复刻：面板宽 224、padding 6、1px 边框 `#26334a`、圆角 10、面板底色 `#141c29`，菜单项 12.5px / hint 10.5px，hover 底色 `#22304a`；11 个菜单项图标（new/import/open/save/export/copy/paste/undo/redo/song/cover）已补入 `icons.go`。
- 交互：点击菜单按钮开/关；点击另一按钮切换；点击项执行后关闭；面板内边距点击不穿透；点击外部仅关闭菜单、本次点击继续落到工具栏/画布（对齐上游 window mousedown 监听）；Esc 关闭；鼠标悬停按钮/项/页签有 hover 态。
- 编辑菜单 复制/粘贴/撤销/重做 已接入真实命令；Github 按钮用 `ShellExecuteW` 打开 `https://github.com/LingFeng-bbben/rb-editor`；Basic/Medium/Hard 难度页签可切换并按难度保存/恢复谱面（首访难度为默认空谱面、BPM 150）。
- 文件菜单 5 项与「歌曲信息…/设置封面…」依赖尚未实现的 P6/P7，点击时弹出原生提示说明归属阶段，不做静默无响应。
- 参照版同状态截图：`ref-menu-file.png`；原生：`fix-menu-file.png`（悬停“打开工程…”）、`fix-menu-edit.png`（悬停“撤销”）、`fix-diff-basic.png`（切到 Basic 后页签高亮）。

### 2) 左侧工具栏固定统一垂直间距

- 新增 `tbDims` 统一计算六个卡片高度，`tbLayout` / `drawToolbar` / `toolbarClick` 三处不再各自重复推导；卡片间距固定 `tbCardGap = 8`，行间距固定 `tbRowGap = 8`。
- 「显示」三行复选框：行距由 15（方框 15 高、上下零间隙）改为 `15 + 8 = 23`，三行之间都有统一 8px 空隙，卡片高度同步 `pad+title+8+(3×15+2×8)+pad`。
- 「音量」两行滑杆间距由 7 改为 8（`20 + 8`），卡片高度同步。
- 默认 1440×900 窗口下工具栏仍无滚动（`maxScroll=0`）；窗口缩到最小 1000×640 时内容按原逻辑滚动，见 `fix-small-window.png`。
- 其它卡片高度（量化 / 放置 / 轨道 / 下落）几何不变；显示与音量卡下方自动顺延对应的 16px/1px 高度增量，卡片之间仍固定 8px。

### 3) 音频波形 / 频谱曲线扩展到整个谱面区域

- 新增 `internal/ui/waveform.go`：`visibleWave` 按上游 `Playfield.tsx drawWave` 的桶→屏幕 y 映射计算可见范围；`bucketColor` 有频谱时按 `frame=round(t/hop)` 取 `rgb` 并 `alpha=0.5`，无频谱时回落 `rgba(0,100,0,.59)`（频谱色做 4bit/通道量化以限制 D2D 画刷缓存增长）。
- `drawWaveSides` 在 `field` 非中央 AUDIO 列的两块区域 `[fieldL, fieldL+546]`（1P 整半区）和 `[fieldL+630, fieldR]`（2P 整半区）绘制波形，各自以半区中心为轴、幅度覆盖半区半宽；绘制在轨道底色之上、网格线/标尺/音符之下。
- `drawWaveCenter` 保留中央 84px AUDIO 列内原始窄幅波形；`drawWaveCol` 原有的半透明底色、边框、中线、AUDIO 标签不变。
- 没有加载音频（`State.Waveform == nil`）时不绘制曲线（与网页版空工程一致）；P3 的 `audio.BuildWaveform / AnalyzeWorker` 将在 P7 音频载入链路接入 `State.Waveform / State.Spectrum`，届时曲线自动出现。
- 合成波形验证程序 `parity/p5/wavepreview/main.go`（同 ui.App 渲染路径，仅注入合成包络与饱和频谱色），配合 `capture-client.ps1` 产出 `fix-wave-expanded.png`：左右半区各出现覆盖整个区域的彩色波形/频谱，中央 AUDIO 列保留窄幅波形。

### 验证命令

```powershell
go test ./internal/ui/ -run 'TestMenuBar|TestToolbarUniform|TestExpandedWave' -count=1
go run ./parity/p5/scriptcheck          # 47 项 PASS（末尾 ALL P5 SCRIPTED INTERACTIONS PASSED）
.\parity\p5\capture-native-fix.ps1      # 产出 fix-*.png
# 波形预览截图：
go build -o .\build\wavepreview.exe .\parity\p5\wavepreview
$p = Start-Process .\build\wavepreview.exe -PassThru; Start-Sleep -Milliseconds 1200
.\parity\tools\capture-client.ps1 -ProcId $p.Id -Out (Resolve-Path .\parity\p5\fix-wave-expanded.png) -ClientW 2498 -ClientH 1521
Stop-Process -Id $p.Id -Force
```
