# P1 里程碑（M1）：Win32 窗口 + Direct2D/DirectWrite 渲染底座

日期：2026-12-18　可执行文件：`native\build\RBEditor-P1.exe`（约 3.2 MB，纯 Go，无浏览器内核）

## 已完成

| 项目 | 说明 | 实测 |
| --- | --- | --- |
| Win32 顶层窗口 | `internal/win32`：RegisterClassExW/CreateWindowExW/消息循环；标题、嵌入图标（与旧版同一份 rsrc syso）、外框 1440×900 逻辑像素、居中、不超过工作区 92% | 2520×1575 @(660,250)，客户区 2496×1519 物理（1426.3×868.0 CSS px @175%） |
| 窗口拉伸 | WS_OVERLAPPEDWINDOW 标准边框可拖拽；WM_SIZE → `Renderer.Resize`（ID2D1HwndRenderTarget::Resize）+ 重绘；WM_GETMINMAXINFO 最小 1000×640 逻辑像素 | 拉到 2900×1750 自适应；请求 1100×760 被钳制到 1750×1120；最大化客户区 3840×2044 |
| DPI | PerMonitorV2（清单 + SetProcessDpiAwarenessContext 运行时兜底）；WM_DPICHANGED 重建渲染目标并调整窗口 | 168 DPI（175%）下 1 DIP = 1 CSS px |
| Direct2D 渲染 | COM vtable 直调（`internal/render`）：Clear、矩形、圆角矩形、椭圆、线段（圆头/虚线/点线）、线性/径向渐变、裁剪 PushClip/PopClip、变换、路径几何（Move/Line/Cubic/Quad/Close，Fill/Stroke）、PNG/JPEG 解码→预乘 BGRA→ID2D1Bitmap→DrawBitmap | 测试卡全部图元通过 |
| DirectWrite 文本 | CreateTextFormat / CreateTextLayout，字号/字重/对齐/换行/行距，DrawText 与 Measure（GetMetrics） | 11–28px、400/500/600/700、等宽 Cascadia Mono、中英文混排正常 |
| 鼠标/键盘/滚轮/定时器 | Handlers 回调已接通（坐标换算为 CSS px，修饰键 MK_SHIFT/MK_CONTROL）；IMM32 输入法留到 P6 自绘输入框时接入 | 仅代码就绪，待交互回放测试 |
| 素材纠偏 | arc_red/arc_blue（192×96）网页版 `.slide__cap` 仅以 36×18（50% 高度）用于顶部弧顶；测试卡改为等比 contain 绘制（48×24），并把全部素材固有/CSS 尺寸写入 `styles-inventory.md` | 测试卡截图已复核 |

## 关键修正记录

- `D2D1CreateSolidColorBrush` / `CreateLinearGradientBrush` / `CreateRadialGradientBrush` 的参数是 `brushProperties` 可选指针（nil = 不透明度 1），不是单独的 opacity/transform 参数。
- `MINMAXINFO` 是 5 个 POINT（40 字节），多写一个字段会把最小尺寸写进 `ptMaxTrackSize`，导致窗口被锁死在 1000×640。
- `DWRITE_PARAGRAPH_ALIGNMENT` 顺序是 NEAR=0、FAR=1、CENTER=2。
- Windows x64 的 `syscall.SyscallN` 经 runtime asmstdcall 会把前 4 个参数同时装入整数寄存器与 XMM0–3，按位传 float32 即可正确调用带浮点形参的 COM 方法。

## 已知偏差（后续阶段处理）

- 客户区比 WebView2 参照版少 2 物理像素（2496×1519 vs 2498×1521 @175%）→ P8 对拍前校准外框尺寸。
- 测试卡里的阴影是层叠圆角模拟，P4/P5 换 D2D 高斯模糊 / 精确复刻 CSS box-shadow。
- 文字垂直位置/行高为 DirectWrite 默认行距，P4 逐项按 CSS line-height 校准。

## 复现

```powershell
cd 'E:\000 app\RB_editer\native'
go build -trimpath -ldflags '-H=windowsgui -s -w' -o .\build\RBEditor-P1.exe .\cmd\rbeditor
.\parity\tools\capture-native.ps1 -ProcId <pid> -Out shot.png -Width 2900 -Height 1750
```