# P4 主界面静态 — 对拍与验收记录

## 范围

| 模块 | 文件 | 内容 |
| --- | --- | --- |
| 顶栏 | `internal\ui\menubar.go` | 品牌图标、文件/编辑菜单、Github、三难度页签（Basic/Medium/Hard） |
| 工具栏 | `internal\ui\toolbar.go` | 6 张卡片：量化 11 键、放置 7 工具、轨道（随机轨道+重新随机）、下落（下落速度 分子/分母/下拉、VO）、显示 3 勾选、音量 2 滑块；底部缩放页脚与覆盖式滚动条 |
| 舞台 | `internal\ui\playfield.go`、`internal\ui\stagebg.go`、`internal\ui\field.go` | 顶部渐变条、图例、双轨列头/TOP 轨/静音按钮、小节线与量化网格、判定线、播放条（播放按钮、`#1`、时间、进度条、`1x`、延迟） |
| 宿主 | `cmd\rbeditor\main.go` | Win32 窗口（PerMonitorV2 DPI、1440×900 逻辑尺寸、最小 1000×640）、客户区拉伸重排、滚轮滚动工具栏、ESC 关闭 |
| 渲染层增强 | `internal\render\render.go`、`internal\render\text.go`、`internal\render\image.go` | 灰度文字抗锯齿、`tnum` 等宽数字排版、位图 mip 预滤波、径向渐变原点语义修正 |

素材：`internal\assets` 嵌入上游 `colette` 背景与部件 PNG；`arc_red/arc_blue` 按上游只用于顶部约 50% 高度区域，没有整高铺满。

## 对拍方法

- 黄金图：`parity\golden\01-main-default.png`，参照版客户区 2498×1521 物理像素（系统 DPI 168 / 175%，对应 1427.43×869.14 CSS）。
- 原生截图：`parity\p4\01-main-default.png`，由 `parity\tools\capture-client.ps1` 调整窗口到同一客户区尺寸后 `PrintWindow` 抓取并裁掉非客户区。
- 区域统计/像素探针/放大裁剪：`python parity\p4\compare-p4.py stats|probe|crop ...`。
- 拉伸验证：`02-main-resized-1850x1180.png`（工具栏出现滚动条，舞台自适应）、`03-main-resized-2900x1750.png`。
- 滚轮验证：在 1850×1180 客户区向工具栏区域投递 3 次 `WM_MOUSEWHEEL(-120)`，截图 diff 包围盒为工具栏区域 `(21, 81, 437, 1150)`，确认工具栏可滚动。

## 最终对拍统计（175% DPI，2498×1521）

| 区域 | meanAbs（0–255 通道均值） | 灰度差 ≤1 像素占比 | 灰度差 >24 像素占比 |
| --- | --- | --- | --- |
| menubar | 0.80 | 97.4% | 0.8% |
| toolbar | 1.09 | 95.3% | 1.1% |
| stage_top | 1.25 | 94.5% | 1.1% |
| field_main | 1.25 | 95.6% | 0.3% |
| legend | 2.73 | 93.8% | 3.5% |
| transport | 1.03 | 97.3% | 0.8% |
| side_red | 1.24 | 96.1% | 1.3% |
| side_blue | 1.46 | 93.1% | 1.3% |
| wavecol | 1.05 | 94.3% | 0.2% |

默认整窗肉眼与黄金图一致；结构、位置、颜色、渐变、圆角和图标无结构性差异。

## 本轮定位并修正的关键差异

1. **工具卡片高度公式**：修正量化的 1 个边框、放置的 2 个边框、下落 mini 按钮高度多算/少算问题，工具栏所有卡片与标题条逐像素对齐。
2. **range 滑块**：未激活时始终先铺 `#3b3b3b` 内轨；激活且值 >0 时才从左填充 `#3fa9ff` 与半径 8 的拇指；`seek=0`、音量 `100%` 均与黄金一致。
3. **D2D 径向渐变原点**：`D2D1_RADIAL_GRADIENT_BRUSH_PROPERTIES.GradientOriginOffset` 是相对圆心的偏移向量而非绝对坐标；修正后舞台径向底、标题辉光、勾选框辉光、播放按钮渐变全部归位（播放按钮中心 `gold=(43,125,203)`、`nat=(43,125,204)`）。
4. **图例底圆与 mip**：`.lg::before` 灰圆 `#888888` 先画再叠 PNG；新增按目标物理尺寸面积平均的 mip 预滤波，小图标圆环不再变细糊掉。
5. **复选框与标签**：改用矢量勾选折线、分段径向辉光收紧尾部；标签基线按实测上移 0.85 CSS 像素。开启态按圆角裁切绘制 1px 高光，解决平铺高光溢出圆角问题。
6. **文字抗锯齿**：D2D 文字切换为灰度抗锯齿（`D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE`），去掉了 ClearType 彩色镶边，菜单栏/工具栏/播放条文字误差同步下降。
7. **等宽数字 `tabular-nums`**：`render.TextStyle` 新增 `Tabular`，用 `IDWriteTextLayout + IDWriteTypography + tnum` 绘制；修正了 `AddFontFeature` 的 8 字节 `DWRITE_FONT_FEATURE` 需按值占用单个寄存器、OpenType tag 低字节在前两个细节。量化、放置、速度输入/下拉、音量读数、轨道表头已启用。
8. **速度下拉**：文本按 Chromium `<select>` 内容区居中（右侧让出 12 CSS 像素），箭头中心 `selW-9`、改细长形（`w=4.05, h=3.9, th=1.05`）；标题文字下移 0.55 CSS 像素。
9. **其他**：`随机轨道` 勾选状态取反修正；`StrokeEllipse` COM 签名修正；主线程 `runtime.LockOSThread()` 防止消息循环跨线程假死。

## 残留差异（P8 全量修差阶段继续跟踪）

- 中文回退字体（微软雅黑粗体回退）在 DirectWrite 下比 Chromium 略粗，如工具栏标题 `量化/放置/…` 像素覆盖多约 10–20%；几何位置已对齐。
- 文字亚像素相位/抗锯齿使个别 50×50 块 meanAbs 约 4–8（如标题、音量 `100%`、下拉数字）。
- `legend` 仍为全图最大误差区（meanAbs 2.73），主要来自中文图例文字与图标边缘抗锯齿，不含布局差异。
- `stagebg` 使用 200px 网格近似 `ti_bg.png` 模糊底图，误差已 ≤1.3。
- 当前验收截图为系统 175% DPI；100% DPI 截图与其余状态留待 P8 全量对拍。

## 复现命令

```powershell
cd native
go build -trimpath -ldflags '-H=windowsgui -s -w' -o .\build\RBEditor-P4.exe .\cmd\rbeditor
$p = Start-Process -FilePath .\build\RBEditor-P4.exe -PassThru; Start-Sleep -Milliseconds 1100
.\parity\tools\capture-client.ps1 -ProcId $p.Id -Out .\parity\p4\01-main-default.png -ClientW 2498 -ClientH 1521
Stop-Process -Id $p.Id -Force
python .\parity\p4\compare-p4.py stats
```