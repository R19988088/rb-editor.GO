# styles.css 数值清单（P0 摘录，P4 逐条映射时扩充）

源文件：`..\..\web-src\src\styles.css`（约 2080 行，含 1816 行有效规则）。
渲染方式：原生版用 Direct2D / DirectWrite，按下列数值 1:1 复刻；CSS px = 逻辑像素（DIP），按 DPI 缩放。

## CSS 变量（:root）

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `--bg` | `#070a0f` | 窗口背景 |
| `--panel` | `#0d131c` | 面板底色 |
| `--panel-2` | `#111926` | 面板次级底色 |
| `--line` | `#202b3c` | 主边框线 |
| `--line-soft` | `#17202e` | 弱分隔线 |
| `--text` | `#e9f0fa` | 主文字 |
| `--muted` | `#7d8ba2` | 次文字 |
| `--muted-2` | `#5b687e` | 更弱文字 |
| `--red` | `#ff3d5f` | 1P 红 |
| `--blue` | `#2fa4ff` | 2P 蓝 |
| `--gold` | `#ffc451` | 判定线/反射/高亮 |
| `--mono` | `"Cascadia Mono", "JetBrains Mono", Consolas, ui-monospace, monospace` | 等宽字体 |

## 字体与基础

- body 字体栈：`"Inter", "Segoe UI", "Microsoft YaHei", "Noto Sans SC", system-ui, sans-serif`（原生版以 Microsoft YaHei UI 为中文主字体，西文 Segoe UI，行高/字号按 CSS 像素值）
- `box-sizing: border-box`；`body { overflow: hidden; user-select: none; }`；`-webkit-font-smoothing: antialiased`
- `input, textarea` 内允许选字

## 整体骨架

- `.app`：`display: grid; grid-template-rows: 46px 1fr; height: 100%`
- `.work`：`display: grid; grid-template-columns: 250px 1fr; min-height: 0`
- `.menubar`：`gap: 14px; padding: 0 12px; background: linear-gradient(180deg, #121a26, #0d141e); border-bottom: 1px solid var(--line); z-index: 60`
- `.brand__logo`：30×30

## 画布几何常量（`src/geometry.ts`，与 CSS 共同决定像素）

| 常量 | 值 |
| --- | --- |
| `BPM`（参考 BPM） | 175 |
| `PX_PER_BEAT` | 76（100% 缩放时） |
| `JUDGE_GAP` | 62（判定线距底部） |
| `HEADER_H` | 48（表头高度） |
| `PAD` | 14 |
| `RULER_W` | 52 |
| `MAIN_LANE_W` / `TOP_LANE_W` | 48 / 48 |
| `TOP_GAP` | 0 |
| `GUTTER_W` | 84（波形列） |
| `SIDE_W` | 48×7 + 0 + 48×3 = 480 |
| `FIELD_W` | 14×2 + 52 + 480×2 + 84 = 1124 |
| 缩放范围 | 0.25 – 4.0（`setZoom`） |

## 需要渲染器支持的特效（按出现次数）

- `gradient(` 20 处（linear 18 / radial 2）
- `box-shadow` 24 处
- `backdrop-filter` 2 处
- `filter:` 4 处
- `transition:` 6 处（原生版动画按相同时长实现或省略；以静态截图一致为准）
- `border-radius` 52 处、`transform` 17 处、`position: sticky` 1 处
- 无 `@keyframes` / `animation` / `clip-path` / `mix-blend-mode`

## 图片素材固有尺寸与 CSS 使用尺寸（P1 实测，P4/P5 必读）

所有素材以 `background: ... center / 100% 100% no-repeat` 或 `contain` 绘制；**不得把非正方形素材拉伸进正方形格子**。

| 素材 | 固有像素 | CSS 类 | 显示尺寸 (CSS px) | 备注 |
| --- | --- | --- | --- | --- |
| note_red / note_blue | 192×192 | `.note--plain` / `.note--vo` | 36×36 | |
| vo_red / vo_blue | 192×192 | `.note--red` / `.note--blue`（默认） | 36×36 | |
| vo_gold_red / vo_gold_blue | 192×192 | `.note--target`（vo 目标）/ `.lg--target::before` | 36×36 / 16×16 | |
| top_red / top_blue | 190×190 | `.note--top` / `.lg--top::before` | 34×34 / 16×16 | |
| target_red / target_blue | 192×192 | `.note--target.note--plain` | 36×36 | |
| ring_gold | 192×192 | `.note--sim::before` / `.long.note--sim .long__head::after` / `.lg--sim::before` | contain / 54×54 / 16×16 | |
| red-hold-head / blue-hold-head | 192×150 | `.long__head` | 36×28 | 圆心在贴图 ~51/150 处，元素 transform translate(-50%,-10px) |
| red-top-hold-head / blue-top-hold-head | 192×150 | `.long--top .long__head` | 36×28 | 顶部（上排）长按头 |
| **arc_red / arc_blue** | **192×96（2:1）** | **`.slide__cap`** | **36×18（仅 50% 高度）** | **只是 slide 头部弧顶，用在顶部区域；绝不可按 1:1 显示** |
| hold_cap_red / hold_cap_blue | 192×96 | `.long__cap` | 36×18（50% 高度） | 环心在贴图底边（100%，y=96/96），底边对齐尾巴时间点 |
| red-top-hold-tail / blue-top-hold-tail | 192×96 | `.long--top .long__cap` | 36×18（50% 高度） | 顶部区域长按尾盖 |
| slide_left_red/blue、slide_right_red/blue | 192×192 | `.slide__node` / `.slide__node--left` | 36×36 | contain，中心对齐节点 |
| topslot | 50×50 | 表头 TOP 格图标 | 14×14（`#888 center/contain`，P4 核对） | |
| note_red（品牌 logo） | 192×192 | `.brand__logo` | 30×30 | |

## 待办（P4）

- [ ] 把 2082 行 CSS 按组件拆成结构化样式表（菜单栏 / 工具栏 / 画布 / 对话框 / 表单控件），每个类记录：尺寸、padding、border、圆角、背景、阴影、字体（字号/字重/颜色/行高）、hover/active/disabled/selected 状态差异
- [ ] 对照 `golden/*.layout.json` 校准每个元素的 rect