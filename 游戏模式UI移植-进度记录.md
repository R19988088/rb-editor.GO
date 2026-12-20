# 游戏模式 UI 移植进度记录（按 APK + 原始素材还原演奏画面）

目标：把 ReflecBeatNext v1.2.0 APK 的**游戏内演奏模式 UI**（场地、背景、判定线、口袋、全部音符/长按/滑条、命中特效、HUD）按 `.so` 里的真实 `sceneElement` 与 GLSL 公式移植进原生版演示模式（自动演奏）。
原则：像素级对齐、以反推实测为准、不猜角度/坐标；渲染优先 GPU（Direct2D 合成预烘焙位图），CPU 只做离线烘焙/回落。

---

## 一、素材来源与权威性（2026-12-19 核对）

| 来源 | 内容 | 结论 |
| --- | --- | --- |
| `素材/03_Colette.zip/00_texture/` | `gm_parts1@2x.png`(1,657,448 B)、`en.lproj/gm_parts2@2x.png`(580,890 B) | 与 APK `assets/official_skin/gm_parts1.png`、`gm_parts2.png` **逐字节相同**；是 shader 的 `gmParts1` / `gmParts2`（2048×2048 图集） |
| `素材/00_Share.zip/00_texture/` | `gm_red_classic.png`(324,167 B)、`gm_blue_classic.png`(329,512 B) | 与 APK 同名文件逐字节相同，1024×512、12 列 × 6 行（帧步距 85、帧尺寸 84）——即 shader 里的 `explosionRed` / `explosionBlue` |
| `素材/00_Share.zip/00_texture/` | `gm_eff.png`(412,009 B) | 1024×512 = shader 里的 `reflesia`（switchLong 条 / bigBang / switchLongMarker 等） |
| `素材/00_Share.zip/00_texture/` | `gm_bg_classic_default.png`(720×1024)、`gm_bg_classic_clear.png`(720×1024)、`gm_bg_clear_eff.png`(720×1024) | 场地背景 / 通关（clear）背景 / clear 光效叠加层，与 APK 逐字节相同 |
| `素材/00_Share.zip/00_texture/` | `gm_eff.png`、`gm_frm_*`、几十套主题皮肤（ice/plasma/colette/limelight…） | APK `official_skin` 之外多出的原始素材；v2.0 先只入库 `classic` 一套，其余仅作后续皮肤切换预留 |
| 两个 zip 的其余目录 | `01_music_select`、`02_music_detail`、`03_howtoplay`、`04_customize`、`05_theme`、`06_search`、`07_credits`、`08_ranking`、`09_store`、`10_tutorial` 等 | 选曲/菜单/教程用，不属于演奏画面，暂不移植 |

APK `assets/official_skin/valanga/` 另有 `obj_bigbang_big_*`、`swich_long_body_*`、`swich_on/off` 等散图，与 `gm_eff.png`（reflesia）中的矩形一致，仅作为对照，不单独入库。

## 二、着色器清单（从 `libandroid_platform.so` 提取，`shader_1~9`）

| shader | 作用 | 状态 |
| --- | --- | --- |
| `shader_1` | 圆角矩形 SDF（通用 UI 盒） | 待翻 |
| `shader_2` | **场景核心**：`topPocket`、`puckSprite`（normal/top/gold/vertical/verticalGold/slideHead*/bigBangPuck/switchLongMarker）、`longCap`、`ribbon`（chainBeam/longHoldBeam/slideRibbon/switchLong*/verticalLongBeam）、`effect`（chordSunburst/jrAttack/jrSparkle/holdJudgmentRing/slideHoldRing/slideSop/longTailFlare/backWallBurst）、`explosion`、`wallSpark`、`judgmentLine` | **v2.0 开始移植（Go）** |
| `shader_3` | 场地/边框烘焙（courtBg + courtBgClear + 主题色 + 边框内发光） | 待接 |
| `shader_4` | 背景 clear 混合（sourceTex ↔ clearTex，`clearMix`） | 待接 |
| `shader_5/6` | bloom 阈值 / 模糊 | 待接 |
| `shader_7` | 最终合成（`scene + 0.31 * bloom`） | 待接 |
| `shader_8` | 字形图集（glyphAtlas） | 待接 |
| `shader_9` | UI 绘制（圆角盒 / 字形 / `gmParts2` 矩形贴图 / 形状条） | 待接 |

`sceneElement` 枚举（来自 shader_2）：`topPocket=2, judgmentLine=5, chainBeam=6, longHoldBeam=7, normalPuck=8, topPuck=9, goldPuck=10, jrAttack=11, wallSpark=12, hitExplosion=13, chordSunburst=14, longCapBracket=15, holdJudgmentRing=16, backWallBurst=19, jrSparkle=20, verticalPuck=21, verticalGoldPuck=22, verticalLongCap=23, slideHeadLeft=24, slideHeadStraight=25, slideHeadRight=26, slideSop=27, slideRibbon=28, bigBangPuck=29, switchLongOn=30, switchLongOff=31, switchLongMarker=32, verticalLongBeam=33, slideHoldRing=34, longTailFlare=35`。

## 三、贴图 ↔ shader uniform 对应（已坐实）

| uniform | 文件（`native/internal/assets/gm/`） | 尺寸 |
| --- | --- | --- |
| `gmParts1` | `gm_parts1.png` | 2048×2048 |
| `gmParts2` | `gm_parts2.png` | 2048×2048 |
| `reflesia` | `gm_eff.png` | 1024×512 |
| `explosionRed` | `gm_red_classic.png` | 1024×512 |
| `explosionBlue` | `gm_blue_classic.png` | 1024×512 |
| `courtBg` | `gm_bg_classic_default.png` | 720×1024 |
| `courtBgClear` | `gm_bg_classic_clear.png` | 720×1024 |
| `gm_bg_clear_eff` | `gm_bg_clear_eff.png` | 720×1024 |

## 四、里程碑

- [x] **P0 素材与 shader 盘点**（2026-12-19）：确认 `素材/` 与 APK official_skin 的字节级对应，明确 8 张 classic 贴图与 9 个 shader 清单。
- [x] **v2.0 渲染内核 + classic 素材入库（阶段一已完成 2026-12-19）**
  - [x] 8 张 classic 贴图解包进 `native/internal/assets/gm/`（`assets.go` `//go:embed gm/*.png`）
  - [x] 新建 `native/internal/gameskin`：从 `shader_2` 逐公式移植图集采样/精灵烘焙（`Pocket` / `Puck` / `LongCap` / `Effect` / `Explosion`，含黑底不透明图的纯加法层处理 `addRGB`）
  - [x] 演示模式接入：场地背景 `gm_bg_classic_default`（cover 铺满 + 0.65 亮度遮罩）、口袋（gameskin 运行时烘焙替换旧 `parts/pocket_*`）、飞行/保持音符头与长按帽（`normalPuck`/`topPuck`/`slideHeadLeft|Straight|Right`/`longCapBracket`）、命中爆炸（`gm_red_classic`/`gm_blue_classic` 12×6 帧，按 `p=age/life → frame=int(p*24)`）
  - [x] 单测 `gameskin/skin_test.go`（加载 / 口袋红蓝差异 / 3 类 puck + 长按帽 / 特效 / 爆炸帧差异）、全量 `go test ./internal/audio/ ./internal/chart/ ./internal/rb/ ./internal/ui/ ./internal/gameskin/ -count=1` 全绿、`go vet` 无输出
  - [x] 构建 `native\build\RBEditor.exe`（12,321,280 B，SHA-256 `57A9A22CAEFE6E8602C4C68C4770F6A75A69E5D7ECA0A645C2C57FD7031CAAD6`）；`demo-shots.ps1` 重抓 `parity\p12\01..13`（03/04 背景与音符已换官方图集；06/08 爆炸为官方帧且无黑底方块）
  - [x] **v2.0 阶段一修正（2026-12-19）**
  - [x] **速度语义修正**：演示「速度」只改音符飞行速度——`demoTraj` 记录 `baseFly`，`setSpeed(s)` 令 `start = hit − baseFly/s`（`hit`、谱面时钟、BGM、打击音时刻均不变）；`demoTick` 墙钟改回 `now += dt`，`enterDemo/demoResumeEngine/demoSwitchDifficulty/restartDemo/demoSeek` 引擎 `SetRate` 全部固定 1.0，`setDemoSpeed` 只重算全部音符 `head.start`（`applyNoteSpeed`）；同轨间距随速度按倍率放大。
  - [x] **上下留空 -20%**：`demoLayoutAt` 顶栏 `44→35.2`、`areaTop 46→36.8`、底栏 `56→44.8`（`progY=h−32`、`hintY=h−12.8`）；HUD 元素按 0.8 比例压紧（按钮高 26、徽标/标题/连击同步上移）。这些留空均为编辑器 UI 布局，不是 `.so` 反推场地常数（`.so` 的 Viewport/unit/主轨坐标/判定线 yEndTop 等一律未动）。
  - [x] 测试更新：`TestDemoSpeedControl` 改为断言墙钟 1x、`hit` 不变、`start=hit−baseFly/speed`、同轨间距按倍率放大、1.0x 精确还原；`TestDemoPanelSwitch` 更新上下留空断言；全量测试与 `go vet` 全绿，重构建与重拍 `parity\p12\01..13`。
  - [x] **长条 ribbon() 移植（2026-12-19）**：`gameskin` 新增 `RibbonBody` / `RibbonDome`，逐 rect 复刻 `shader_2` `ribbon()`：`chainBeam(6)` 队伍色 28×32 条带；`longHoldBeam(7)/verticalLongBeam(33)` 队伍色/`variant&1` 金色 160×36 条带 + 116×54 端帽 dome（`variant&2` 省略头端帽）；`slideRibbon(28)` 金色 160×36 条带，`spriteVariant==1` 在 extents 端加 116×54 金色 dome；`switchLongOn/Off(30/31)` reflesia 48×312 条带。坑：`gmParts1` 条带/端帽透明区（A=0）保留非 0 RGB（如 255,255,190），GL 上传按预乘 alpha，烘焙时先 `rgb*alpha` 再 `addRGB` 才能遮住圆拱外透明区。`gm_demo.go` 新增 `gmDrawRibbon`（本体沿段长拉伸、旋转角 `atan2(-dx,dy)`；dome 中心在端点外侧 `27u`、u=width/160，平边贴端点）；`demo.go` 长按光带（尾→头、两端 dome、多段只在最外两端加帽）、slide 光带（头→尾、末段 variant=1 尾端 dome）、长按尾珠改用官方 `normalPuck/topPuck` 精灵；旧矢量光带/旧尾珠贴图保留回落。当前编辑器映射宽度：长按 `1.20×sz`、slide `0.55×sz`（视觉宽度参数，非 `.so` 常量）。新增 `TestRibbonBake`；全量测试与 `go vet` 全绿，重构建（12,336,640 B，SHA-256 `C6DA69CBC8902D6BBB8A09BCF0AAA2AA00402BDC1C470D5D3752BE0831E5D466`），重拍 `parity\p12\01..13`。
  - [x] **长按尾珠 / slide 光带官方精灵接入**（同上）
  - [x] 音符朝向（orientation 参数）与长按帽/尾珠旋转按 `.so` 落地（2026-12-19，详见下方 v2.2）：`angle = side==1 ? π : 0`；slideHead 阈值 `±1e-9` 分 24/25/26；长按帽 = 轨迹切线 − π/2，bracket(15)+cap 同角度双层，variant +2=TOP；vertical 取 base angle；蓝方尾珠旋转 180°。测试 `TestDemoLongCapOrientation`、`TestSlideHeadVariantThreshold`
  - [x] slideSop(27) / holdJudgmentRing(16) / slideHoldRing(34) 已按 `.so` 接入（2026-12-20，见 v2.3）
  - [x] `wallSpark(12)`（NoteBorn variant0 + 撞墙星芒 variant1）与 slide 尾端 `longCapBracket(15 variant1)` + 15Hz `longTailFlare(35)` 已接入（2026-12-20，见 v2.4）
  - [ ] 其余 sceneElement（`jrAttack`、`jrSparkle`、`backWallBurst`、`bigBangPuck`、`switchLongOn/Off/Marker`、vertical 类等）与拖尾样式继续对照 `buildSceneSnapshot` 接入
- [x] **v2.1 加法发光混合 / 同押 sunburst / chainBeam 连线（2026-12-19）**
  - [x] **渲染器迁移到 D3D11 + DXGI swapchain + D2D1.1 `ID2D1DeviceContext`**：因 D2D1.0 `ID2D1HwndRenderTarget` 无混合模式 API，新增 `native/internal/render/d3d_target.go`（`D3D11CreateDeviceAndSwapChain` BGRA8/DISCARD/双缓冲 + QI `IDXGIDevice` → `D2D1CreateDevice` → `CreateDeviceContext` → `CreateBitmapFromDxgiSurface` + `SetTarget`），提供 `SetAdditive(true/false)`（`ID2D1DeviceContext::SetPrimitiveBlend`：SOURCE_OVER=0 / ADD=3）与 `SupportsAdditive()`；D3D 初始化失败时仍回落旧 HwndRenderTarget。
  - [x] **关键坑①（target 位图）**：`D2D1_BITMAP_PROPERTIES1` 不能传 NULL，且 `Options` 必须为 `TARGET|CANNOT_DRAW = 3`（`TARGET=1` 返回 E_INVALIDARG）；`IID_IDXGISurface={cafcb56c-6ac3-4889-bf47-9e23bbd260ec}`；`IID_IDXGIDevice={54ec77fa-1377-44e6-8c32-88fd5f44c84c}`，传给 `D2D1CreateDevice` 前必须由 `ID3D11Device::QueryInterface` 取得。
  - [x] **关键坑②（路径静默失效）**：`ID2D1DeviceContext` 只接受由**它自己的工厂**（`ID2D1Resource::GetFactory` 槽位 3，返回 AddRef 的 `ID2D1Factory1`）创建的路径几何与 StrokeStyle；若仍用独立 `D2D1CreateFactory` 工厂（`r.factory`）创建并传给 `FillGeometry/DrawGeometry`，调用会静默失败且当帧后续所有绘制指令全部失效（表现为编辑器只剩背景和个别圆角面板、音符/文字/按钮消失，EndDraw 仍返回 S_OK）。`path.go` 新增 `targetFactory()`，`NewPath` / `StrokeDashed` / `render.strokeStyle` 全部改用目标工厂创建后再 Release。
  - [x] **关键坑③（SetDpi）**：`ID2D1RenderTarget::SetDpi` 两个 float 参数直接经 `win32.ComMethod(..., f32(dpi), f32(dpi))`（Go 1.27 `syscall.SyscallN` 路径）可正常调用；已移除临时手写 `d3d_call_amd64.s` 汇编，清理全部调试探针/日志代码。
  - [x] **加法发光语义落地**：`shader_2` 的 ribbon/chainBeam/longHold/slide/pocket/effect/explosion 输出 `vec4(rgb, 0)`，GL 为 `glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA)` ⇒ `dst.rgb += src.rgb`（PS 线性减淡）。`demo.go` 对场地口袋、slide 光带+节点光球、chainBeam、长按光带/端帽/尾珠光晕、飞行拖尾+光晕、命中爆炸、同押 sunburst 均走 `SetAdditive(true/false)`，随后 source-over 的 puck/文字/UI 恢复正常叠色；`drawDemoTrail` 重写为 3 层（柔光/队伍色/白芯）沿 FoldedFlight 采样路径加法叠加。
  - [x] **同押（sim）chordSunburst**：`buildSceneSnapshot` 在 `LiveNote+0x7a==1` 发 element 14，贴图 `gmParts1 rect(1376,4,1576,204)`（200×200 金色太阳放射环），直径系数 `1.55 + 0.1×剩余命中秒数`（`.rodata` 0x23e48=1.55、0x23f20=0.1），shader 乘 `coreColor.a` 且 alpha=0 → 加法；`gm_demo.go` 新增 `gmDrawSimBurst`，`drawDemoFly/drawDemoHold` 的 `o.sim` 分支优先走官方图（旧 `drawSimRing` 保留回落）。
  - [x] **连锁（chain）连线**：`demoObj` 增加 `chainPrev/chainNext`（由 `demoConv` 的 rbff C0.l/C0.m 链指针经 note 下标映射得到）；新增 `drawDemoChainBeams`，链两端同 side、非 slide、都处于 `[head.start, hitT]` 时按两端当前 `posAtK` 屏幕位置用官方 `chainBeam` 条带加法绘制（宽度系数 `0.55×sz` 为编辑器取值，非 `.so` 常量）；旧加法 `DrawLine` 回落。
  - [x] 测试/构建：`go build ./...`、`go test ./internal/audio/ ./internal/chart/ ./internal/rb/ ./internal/ui/ ./internal/gameskin/ ./internal/render/ -count=1`、`go vet ./internal/render/ ./internal/ui/ ./internal/gameskin/` 全绿；`native\build\RBEditor.exe` 12,361,216 B（SHA-256 `8E75386BCA0699246929912E83A62F8BE6CBBD6818691C1BB62CE521C371579C`）；`demo-shots.ps1` 重抓 `parity\p12\01..13`（编辑器全 UI、演示场全音符/光带/加法发光/金色同押光环/chain 连线/HUD/右侧难度速度重开面板/完成卡片/暂停遮罩均正常）。
- [ ] **后续场地/判定线/背景 post**：`gm_frm_*` 边框、`judgmentLine` shader 公式、`shader_3/4` 背景 clear 混合
- [ ] **v2.2 全量 sceneElement**：`buildSceneSnapshot` 里每个元素的坐标/尺寸/颜色/生命周期从 `.so` 补齐（JR、大爆炸、switch 长按、滑条节点、wallSpark 等）
- [ ] **v2.3 HUD/判定层**：`shader_8/9` + `gmParts2` 数字/判定字（JUST/GREAT/GOOD/MISS）、连击、分数、.Reflec Gauge、完成画面
- [ ] **v2.4 像素对照验收**：按帧对比官方素材/公式输出，输出验收报告

## 五、已知风险 / 待确认

1. `explosionRed/Blue` 的 `spriteVariant` 与 `glowStrength`（帧索引 = clamp(int(glowStrength·24),0,23)）的来源参数需从 `buildSceneSnapshot` 核实；v2.0 先按 `variant=0` 映射命中动画。
2. `gmParts1/2` 图集在 GL 里是否翻转 V：现有 `pocket()` 烘焙（`tp_bake.py`）按左上原点直接取矩形并通过真机对照，沿用同一约定。
3. ~~加法混合在 Direct2D source-over 下以预烘焙近似~~ → **v2.1 已解决**：渲染器迁移到 D3D11+DXGI+D2D1.1 `ID2D1DeviceContext`，使用 `SetPrimitiveBlend(ADD)` 做真实加法发光（见第四节 v2.1）；source-over 回落路径仍保留旧近似。
4. `shader_2` 的 `judgmentLine` 是逐像素指数函数，屏幕全宽长条，后续用预烘焙 1D LUT 或分段贴图实现。

## 六、变更记录

- 2026-12-19：创建文档；开始 v2.0（classic 素材入库 + `gameskin` 包 + 演示模式接入）。
- 2026-12-19 v2.0 阶段一：8 张 classic 图集入 `native/internal/assets/gm/`；`internal/gameskin` 完成 `shader_2` 的 `sprite()/parts()/teamRect()` 采样与 pocket/puck/longCap/effect/explosion 烘焙公式；`ui/gm_demo.go` + `demo.go` 接入背景/口袋/音符头/长按帽/命中爆炸，旧 `parts/*` 保留回落；修复黑底不透明爆炸图集被误当 alpha 贴图的黑方块问题（纯加法层改为 `addRGB` + `alpha=max(rgb)`）；测试与截图全过。坑：`gm_red_classic/gm_blue_classic/gm_eff` 是 A=255 黑底图，必须按 shader 的 `vec4(rgb,0)` 加法语义处理，不能按 alpha 覆盖。
- 2026-12-19 v2.0 阶段一修正：修复「速度」误用 `engine.SetRate` 导致整曲/音频变速的问题——歌曲与谱面时钟固定 1.0x，速度只作用于音符飞行（`start=hit−baseFly/speed`，间距按倍率放大）；演示面板上下留空各减 20%（顶 46→36.8、底 56→44.8，均属编辑器 UI 布局，未改 `.so` 场地常数）；构建 `RBEditor.exe` 12,322,304 B（SHA-256 `EEB567FEC7C6DC816E77E101E40E131BFB9C2558BB9D9CF6FE510F7B12B3D31F`），重拍 `parity\p12\01..13`。
- 2026-12-19 v2.0 ribbon/dome 移植：`internal/gameskin` 新增 `RibbonBody/RibbonDome` 覆盖 shader_2 `ribbon()` 全部元素（chainBeam/longHoldBeam/verticalLongBeam/slideRibbon/switchLongOn/Off），端帽 116×54u 与 shader 同公式；`demo.go` 长按光带与 slide 光带改用官方条带+端帽，长按尾珠改官方 puck；`gm_demo.go` 新增 `gmDrawRibbon`；`TestRibbonBake` 新增；全量测试通过；构建 `RBEditor.exe` 12,336,640 B（SHA-256 `C6DA69CBC8902D6BBB8A09BCF0AAA2AA00402BDC1C470D5D3752BE0831E5D466`），重拍 `parity\p12\01..13`。
- 2026-12-19 v2.1 加法发光/同押/chain：新增 `render/d3d_target.go` 迁移到 D3D11+DXGI swapchain+D2D1.1 DeviceContext 并支持 `SetPrimitiveBlend(ADD)`；修复路径几何/描边样式必须用目标自身工厂（`ID2D1Resource::GetFactory`）否则 `FillGeometry` 静默废掉当帧后续绘制的关键坑；`demo.go` 接入真实加法发光（口袋/slide/chain/longHold/拖尾/爆炸/同押）、新增 `drawDemoChainBeams`、`gm_demo.go` 新增 `gmDrawSimBurst`（chordSunburst 公式+官方图），旧矢量/旧贴图保留回落；清理 D2D 调试探针与临时汇编；构建 `RBEditor.exe` 12,361,216 B（SHA-256 `8E75386BCA0699246929912E83A62F8BE6CBBD6818691C1BB62CE521C371579C`），重拍 `parity\p12\01..13`。
- 2026-12-19 v2.2（offset 语义修正 + 音符朝向反推 + 旋转坐标修复）：
  - **谱面 offset 语义重构**：用户更正「offset 是音符区域起点，不是音频位置」。`ChartData.OffsetMS` → `ChartData.NoteOffset`（json `noteOffset`，默认 62 CSS px，范围 24..420，整 px）；音频提前量固定 `audio.ClientLeadMS=1500`，导出不再平移谱面时间；`judgeY=hState−NoteOffset` 只上下移动音符/网格/BPM 线/判定线，波形/音频不动；旧 `offsetMs` 读取时忽略；右侧栏 label 改「音符区域起点」后缀 `px`。相关 `chart/offset.go`、`rb/proj_file.go`、`rb/export.go`、`ui/playfield.go`、`offsetfield.go`、`waveform.go`、`rightpanel.go`、`project.go` 等全量改完，`TestNoteOffsetMovesNotesNotAudio` 等通过。
  - **`.so` 音符朝向反推落地**：`buildSceneSnapshot` 场景元素 `+0x40` angle：普通/金/vertical/top puck 与 slideHead 为 `side==1 ? π : 0`（不是轨道角）；slideHead 变体用 `±1e-9` 分 26 右斜 / 24 左斜 / 25 直落；长按 helper a939c 同角度发 `longCapBracket(15)` 与 cap（variant 1/3 与 0/2 区分普通/TOP），非 vertical 长按帽角 = 轨迹切线 − π/2，vertical 取 base angle；蓝方长按尾珠旋转 180°。`gm_demo.go` 新增 `demoLongCapDeg`、`gmDrawSpriteRot`、`gmDrawNoteHead(angleDeg)` 双层帽；新增 `gm_demo_test.go` 两条测试。
  - **越界红球 bug 根因与修复**：`gmDrawSpriteRot` 在 `pushRotate(cx,cy,deg)` 后仍用屏幕坐标矩形绘制，D2D 二次平移旋转把旋转过的长按帽甩到右侧面板外（05 截图 CSS≈(1394,434)）；改为旋转分支用局部坐标 `rect(-w/2,-h/2,w,h)`，非旋转分支保持屏幕坐标。重拍 `parity\p12\01..13`：05 越界精灵消失，03–13 右侧面板区粉红像素扫描为 0。
  - 测试/构建：`go test ./internal/ui/ ./internal/chart/ ./internal/rb/ ./internal/gameskin/ ./internal/audio/ ./internal/render/ -count=1` 与 `go vet ./internal/render/ ./internal/ui/ ./internal/gameskin/` 全绿；`native\build\RBEditor.exe` 12,363,264 B（SHA-256 `990184FBB8AA1F8DD4B66F276597681E673B4FDF9C176276E9C6E860D350771B`）。
- 2026-12-20 v2.3（`.so` 按住环 + slide 滑行段 + slideSop 验收）：
  - **slideSop(27) 已验收**：`gmDrawSlideSop` 对 `demoObjSlide` 生效；放大 `07-demo-slide-blue.png` 确认蓝 slide 的条纹三角箭头指向屏幕右侧（2P 翻转后实际滑行方向），`06-demo-slide-red.png` 5.699s 红 slide 命中后滑行时可见箭头。此前 07 裁剪未看到是因为坐标裁到了普通音符；07 抓帧时已过 hit 且旧实现命中后不再绘制 slide 头。
  - **holdJudgmentRing(16) / slideHoldRing(34)**（`buildSceneSnapshot` a8aa4–a8b14）：`d2 = LiveNote+0xc0 × 1.8125`（环直径 = 音符直径 × 1.8125）；`w8=[sp+0xe0]` 为 kind：`kind==3`(slide) → 34，否则 → 16；`w4=[sp+0x2ac]` = hash 随机变体 0..4（`a6adc`）；角 `d0 = (slide ? −[sp+0x2b0] : [sp+0x2b0]) + [sp+0x280]`，`[sp+0x2b0]` 为 `[0,2π)` 随机角（`a6ae0`：随机整数 × `0x23fd8 = 2.0943951023931953e-06 = 2π/3,000,000`），`[sp+0x280]` 红 0 / 蓝 π。`shader_2 effect()` 返回 `.rgb` → 加法发光（`SetAdditive`）。`gameskin.Effect` 已有两元素 rect 表（HoldJudgmentRing 3×2 含 JUST/三角环，SlideHoldRing 2×2 黄/红/蓝/薄荷）；`demo.go` `demoObj` 新增 `ringAng/ringVar`，在 `buildDemo` 末尾用确定性 splitmix64 派生（不消耗布局 RNG）；`gm_demo.go` 新增 `gmDrawHoldRing`/`demoHoldRingDeg`；`drawDemoHold` 对长按按住期画 16，`drawDemoObjects` 新 3.5 段对 slide 滑行期画 34。
  - **slide 命中后滑行段**：`.so` 在 `kind==slide && state!=3` 持续发 `slideHead(24..26)` + `slideSop(27)` + `slideHoldRing(34)`（位置=LiveNote 当前滑行点）；新增 `demoSlideXAt` 沿 `demoNode` 按时间线性插值 x、y=1.0（末节点后停在末节点），`hitT<t≤endT` 绘制滑行 puck + 条纹箭头 + 按住环。`06`（5.699s）红 slide 滑行中、`07`（7.664s）蓝 slide 顶部滑行中均可见；`05`（4.585s）蓝长按按住出现随机旋转的 JUST 环。
  - **测试/构建**：新增 `TestDemoHoldRingDeg`、`TestDemoSlideXAt`；`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1`、`./internal/gameskin/` 通过；`native\build\RBEditor.exe` 12,370,432 B（SHA-256 `7BCC4B1FAB05B170C75B25B36C3FEF0B30F3BFA9730B9FB3988BA9E729EE2E39`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`。
  - **下一步**：`longTailFlare(35)`（条件 `w3c!=0 && [sp+0x2c4]==1`；`[sp+0x2c4]` = `(x mod 66667) < 33333` 的 66.667s 周期方波）、`wallSpark/jrAttack/jrSparkle/backWallBurst`、`judgmentLine(5)` 独立 pass（shader 公式已有）、`gm_frm` 边框、`shader_3/4` 背景、HUD `shader_8/9`、`y0.a` 随机轨布局（#18）。
- 2026-12-20 v2.4（`.so` wallSpark(12) + slide 尾端弧帽/尾光）：
  - **longTailFlare(35) 归属坐实**：重读 `buildSceneSnapshot` a84d0–a8d44，段循环按 slide 节点（24 B）遍历；`w28 = (kind==3 && x25==1 && d15>=d7)` 为 **slide 末段进入可见阈值**；a8c18 以尾节点 `(d14,d15)` 与当前点取屏幕切线 `atan2(Δy·sy, Δx·sx) − π/2`，a8cd4 在尾端点发 `longCapBracket(15, variant=1)`（彩虹弧帽），a8cd8–a8d40 当 `[sp+0x3c]!=0 && [sp+0x2c4]==1` 再发 `longTailFlare(35)`，半径 = `LiveNote+0xc0 × 1.6129`（`0x23d28`）。`[sp+0x2c4]` 的 66667 周期按 hitExplosion `400000.0µs` 证实时间单位为微秒 → `(nowUS mod 66667) < 33333`，即 **15 Hz 闪烁**（此前误记为 66.667s 周期）。`shader_2` 对 15 正常混合、35 取 `.rgb` 加法。
  - **wallSpark(12) variant0 = NoteBorn 光球**（a7098–a719c）：非 JR 子音符且未非 JUST 判定的音符，起飞后 220000µs 内，在轨迹起点 `(traj.x0, yStart)` 发 `gmParts2` 红 415,760–564,898 / 蓝 619,760–768,898 光球，尺寸 `d×d·138/149`；`frac=age/220000`，半径 `= min(0.4·frac+0.45, 0.85)·curve`，`alpha=(1−frac)·0.42`，`glowStrength=0.35`，输出 `.rgb` 加法。
  - **wallSpark(12) variant1 = 撞墙星芒**（a7cc4）：`FoldedFlight::recentWallBounces(span<WallBounce,8>)` 取最近 130000µs 内撞墙点，`frac=age/130000` 时 court 半径 `0.052−0.028·frac`，`alpha=1−frac`；朝向按镜像后 `bounce.x<0.5` 查 `0x23c80` 表（左半场 `+π/2`、右半场 `−π/2`）；贴图走 `effect()` 默认矩形（`644,28–826,146` / `850,29–1029,147`，5 颗白芯星芒拱形）→ 加法。
  - **实现**：`gameskin` 新增 `Skin.NoteBorn`；`gm_demo.go` 新增 `gmDrawNoteBorn` / `gmDrawWallSpark` / `gmDrawSlideTail`；`demo.go` 新增 `demoWallBounces`（解析展开坐标穿整数求撞墙时刻/坐标，最多 8 个）、`demoNoteBornAnim`、`demoWallSparkAnim`、`demoSlideTailDeg`、`demoFlickerOn`，`drawDemoObjects` 增 1.2 段 slide 尾帽/尾光与 2.5 段 wallSpark（NoteBorn + 撞墙星芒）。
  - **测试/构建**：新增 `TestDemoWallBounces`、`TestDemoNoteBornAndWallSparkAnim`、`TestDemoFlickerOn`、`TestDemoSlideTailDeg`；`go test ./internal/gameskin/ ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 与 `go vet ./internal/render/ ./internal/ui/ ./internal/gameskin/` 通过；`native\build\RBEditor.exe` 12,385,792 B（SHA-256 `EE5B803110C729C2146E716B68B968A500A01DE9913F269BDBFCD116B878E8DE`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`：`06` 红 slide 光带右端可见彩虹弧帽，`07` 蓝 slide 顶线右端可见蓝白弧帽；临时烘焙预览确认 NoteBorn 光球 / 撞墙五角星芒 / 尾光贴图正确（临时测试文件已删除）。
  - **下一步**：`jrAttack(11)`、`jrSparkle(20)`、`backWallBurst(19)`、`bigBangPuck(29)`、switch/vertical 类、`judgmentLine(5)` 发射参数、`gm_frm` 边框、`shader_3/4` 背景、HUD `shader_8/9+gmParts2`、`y0.a` 随机轨布局（#18）。
- 2026-12-20 v2.5（去掉音符小尾巴 + 移除多音符连线 + shader_3 内边框）：
  - **去掉音符拖尾**：删除 `demo.go` 的 `drawDemoTrail` 与 `drawDemoFly` 内调用；用户截图红箭头指出的绿色 TOP 音符下方细长tail是编辑器自制拖尾，不是 `.so` 元素（v2.1 曾误加），飞行音符现只保留自身光晕与官方 puck。
  - **多音符连线核查**：逐条核对 `buildSceneSnapshot` 全部 26 处场景发射（`a916c`/`a905c`/`a939c`）与手写栈 `29` 发射，`.so` v1.2.0 **无任何 chainBeam(6) 发射**；`chainBeam` 只在 `shader_2` 保留常量/分支，`chainGroupId` 只参与 `y0.a` 随机轨/链组布局。因此移除 `drawDemoChainBeams`、`demoObj.chainPrev/chainNext` 和仅服务连线的 `demoIdx` 映射；`demoConv.chainNext/chainPrev` 布局逻辑保留。结论：这版 `.so` 不会绘制多音符之间的连线。
  - **shader_3 classic 内边框**：`drawDemoCourt` 背景图后按 `theme=0` 公式 `edge=(136,188,235)/255`、`line=1−smoothstep(0.35,1.5,min(inset.x,inset.y))`、`mix(ink,edge,line×0.72)` 补 1 物理像素（`c.bw`）内描边。
  - **验证/构建**：`gofmt`、`go vet ./internal/ui/ ./internal/gameskin/ ./internal/render/` 无输出；`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 通过；`native\build\RBEditor.exe` 12,380,160 B（SHA-256 `E8461F7359793E743EA1EA392A84233873B8B1C4ECEBC78F28454EF8E4921F50`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`，03/04/06 已无拖尾。
  - **下一步**：`jrAttack(11)`、`jrSparkle(20)`、`backWallBurst(19)`、`bigBangPuck(29)`、switch/vertical 类、`judgmentLine(5)` 发射参数、`gm_frm` 边框、`shader_3/4` 完整背景（clearState 混合/framePass）、HUD `shader_8/9+gmParts2`、`y0.a` 随机轨布局（#18）。
- 2026-12-20 v2.6（`.so` 判定线 judgmentLine(5) + 四段场地侧轨线）：
  - **判定线 judgementLine(5)**：buildSceneSnapshot `a63a4–a64d8` 无条件发两条——蓝方 court `(0,0)→(1,0)`、红方 `(0,1)→(1,1)`；`primary=[0x23410]=(0.92,0.98,1,1)`；蓝 rim=`[0x23870] (0.0784,0.7843,1,1)`、红 rim=`[0x23880] (1,0.1843,0.5569,1)`；半径 `viewport.unit×2.24`（0x23fb0）；`glowStrength=0.8×拍脉冲`。拍脉冲来自 BPM 事件表：`beat=beatStart+Δt·bpm/60`，`pulse=0.3+0.7·(1−frac(beat))`（拍点 1.0→拍尾 0.3），无事件默认 150 BPM。片元：`y=|p.y|/max(0.75,r)`、`beam=exp(-y²·0.75)`、`glow=exp(-y·0.37)·0.36`、`band=(y−12)·0.59`、`reflection=exp(-band²)·0.24`、`alpha=min(1,beam+(glow+reflection)·glowStrength)`、`laser=mix(rim,core,exp(-y²·4))`；vertex 纵向 padding `max(radius·17,3)+2` 覆盖 y∈[−18,18]。实现用 D2D 纵向线性渐变（59 个对称停靠点）上下各画一条，1P 单屏现在也按 `.so` 同时显示顶部蓝线和底部红线；2P 蓝翻转后 y=0 与顶部蓝线同位。
  - **四段侧轨线**：buildSceneSnapshot `a618c–a6388` 用 element 0 / shape=2 通用 SDF 胶囊线画 court 左右边缘（x=0/1）：y 0→0.5 蓝（primary 0x23870、secondary 0x23300=(0.2,0.42,1)）、y 0.5→1 红（primary 0x23880、secondary 0x239a0=(0.55,0.35,1)）；半径 `viewport.unit×0.96`（0x23d20），`glowStrength=0.18`（0x3e3851ec）。实现按 shader 通用 SDF（rim 占比 0.75 近似 + 外晕 alpha=0.18×0.28、宽 2(r+2)）画 4 条圆头线。
  - **代码改动**：`demoState` 增 `bpms []chart.BpmEvent`（buildDemo 拷贝排序）；新增 `demoBeatPulseAt`、`demoJudgmentRow`、`demoJudgmentStops`、`drawDemoCourtRails`、`drawDemoJudgmentLines`；`drawDemo` 在画完场地后依次画侧轨、判定线；删除旧的三层矩形主判定线。
  - **测试/构建**：新增 `TestDemoBeatPulseAt`、`TestDemoJudgmentRow`；`gofmt`、`go vet ./internal/ui/ ./internal/gameskin/ ./internal/render/` 无输出；`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 与全量核心包测试通过；`native\build\RBEditor.exe` 12,387,840 B（SHA-256 `BB7B0D9BAAC6E1E6347055A0E500A033C564CD31B3EEB9945F4EB2445278A353`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`，`03` 可见顶部蓝判定线、底部红判定线、左右侧轨蓝/红两段及外晕。
  - **下一步**：`jrAttack(11)`、`jrSparkle(20)`、`backWallBurst(19)`、`bigBangPuck(29)`、switch/vertical 类、`gm_frm` 边框、`shader_3/4` 完整背景（clearState 混合/framePass）、HUD `shader_8/9+gmParts2`、`y0.a` 随机轨布局（#18）。
- 2026-12-20 v2.7（长按按住期 longTailFlare(35)）：
  - **反推 helper a939c**：a9928 判 `[x19+0x10]==1`（按住态）；a9940 再判 `[x19+0xa0]==1` → a99c0 发 element 35 `longTailFlare`，半径 `[note+0x30]×1.6129`（`0x23d28 = 1/0.62`），位置/角度与长按帽相同（`d16 = atan2 + −π/2`），`spriteVariant=0`，颜色/side 同音符；随后 a9a4c 发 element 16 `holdJudgmentRing`（半径 ×1.8125，随机角 + 随机变体）。头部 cap 变体确认：a9808 `csinc w4,w8(3),wzr,ne` → `1` 普通 / `3` TOP；a9914 `csel w4,w8(2),wzr,ne` + a9908 `csel w1,w10(23),w20(15),ne` → `0`/`2`（vertical 用 23），与现有双层帽一致。
  - **实现**：`gm_demo.go` 新增 `demoLongTailFlareScale=1.6129`、`demoLongTailFlareDiam`、`gmDrawLongTailFlare`（slide 尾端与长按共用，`Effect(LongTailFlare,blue,0)` 加法 + 旋转）；`gmDrawSlideTail` 改调公共函数；`drawDemoHold` 在 `demoFlickerOn(d.now)` 时于 `gmDrawHoldRing` 之前叠加 flare(35)。
  - **验证/构建**：新增 `TestDemoLongTailFlareDiam`；`gofmt`、`go vet`、`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 通过；`native\build\RBEditor.exe` 12,388,352 B（SHA-256 `792B4FFF73E190E82901E11F5E7B070C7D3B694DA3EA50A7DA376A517466D82B`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`。
  - **下一步**：`jrAttack(11)`、`jrSparkle(20)`、`backWallBurst(19)`、`bigBangPuck(29)`、switch/vertical 类、`gm_frm` 边框、`shader_3/4` 完整背景（clearState 混合/framePass）、HUD `shader_8/9+gmParts2`、`y0.a` 随机轨布局（#18）。

- 2026-12-20 v2.8（vertical 长按与音符元素接入 + TOP 长按金色光带）：
  - **反推依据**：`buildSceneSnapshot a842c` 主音符选择：`+0x7c!=0` 纵向，`+0x78!=0` JustReflec/金色 → `verticalPuck(21)/verticalGoldPuck(22)` 或 `normalPuck(8)/goldPuck(10)`；长按辅助 `a97c0` 光带按 `+0x7c` 选 `verticalLongBeam(33)`/`longHoldBeam(7)`，`spriteVariant = (top?1:0) | (topFlag xor 1 & gold ? 2 : 0)`（`variant&1=topLong 金色条带/端帽，variant&2=omitHeadDome`）；长按帽 `a9924` 在 vertical 时 `csel w1=23 (verticalLongCap)`，括号层仍 `longCapBracket(15)`。
  - **实现**：`demoPlan`/`demoObj` 新增 `vert`（`plan.vert` 来源 `demoIsVertical`，slide 恒 true），`buildDemo` 三类对象写入；`gmObjElement` 纵向普通音符返回 `VerticalPuck(21)`；`gmDrawNoteHead` vertical 长按的大帽层改用 `VerticalLongCap(23)`；`drawDemoHoldBeam` vertical 改用 `VerticalLongBeam(33)`、TOP 长按传 `variant=1`。因编辑器谱面模型暂无 `isJustReflec`，金色 puck（10/22）分支保留到 gameskin 但无触发来源；`switch_long/bigbang/JR` 同样因 `chart.NoteKind` 不含对应 kind 无法由当前谱面产生，未伪造触发。
  - **验证/构建**：新增 `TestDemoVerticalPuckElement`；`gofmt`、`go vet ./internal/ui/ ./internal/gameskin/ ./internal/render/`、`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 通过；`native\build\RBEditor.exe` 12,389,376 B（SHA-256 `7239149931F204F73F149CC9F55AD99A3BA0D0E73F2DEADFFE433D2B675B111D`）。
  - **剩余不可落地/待确认项**：`y0.a` 随机轨布局 0x043b–0x08f8（未逐分支翻译，当前仍回退编辑轨道）；`jrAttack(11)/jrSparkle(20)` 需 JR 子链；`switch_long(30–32)/bigBangPuck(29)` 需谱面新 kind；`backWallBurst(19)` v1.2.0 未找到发射点；`shader_3/4` clearState 触发条件与 HUD `shader_8/9` 字体/布局未完成反推；`gm_frm` 边框 APK 无资源。

- 2026-12-20 v2.9（shader_3 framePass 场地外框 + 素材来源核对）：
  - **反推**：`shader_3` 的 `framePass` 分支不含任何贴图采样，为纯过程式场地外侧 chrome：classic theme=0 垂直渐变 `(16,25,38)→(11,17,26)`；对角斜纹 `stripe = smoothstep(0.79,0.97,fract((px.x+px.y)/max(8,18·stageScale)))`，`ink += 0.025·stripe·edge`；场地外沿 `distanceToCourt` 的 halo `0.21·exp(−d/max(1,10·stageScale))` + 描边 `width=max(0.7,1.8·stageScale)`，`mix(ink, edge=(136,188,235)/255, glow+0.68·line)`。`gm_frm_classic_*.png` 在 9 个 shader 里均无采样入口，v1.2.0 游戏内边框不是 gm_frm 贴图，因此不绘制该图。
  - **素材核对**：`internal/assets/gm/gm_parts1.png` 与 `03_Colette.zip` 的 `gm_parts1@2x.png` SHA-256 完全一致；`gm_parts2.png` 与 `en.lproj/gm_parts2@2x.png` 一致；`gm_bg_classic_default/clear`、`gm_bg_clear_eff`、`gm_red/blue_classic`、`gm_eff` 均取自 `00_Share.zip` 的 `00_texture/`。根目录 `素材/gm_parts1.png` 是 1024 低清版，工程继续用素材包内 @2x 2048 原图。
  - **实现**：`demo.go` 新增 `demoSmoothstep`、`demoFrameRingAlpha`、`drawDemoFrame`；`drawDemo` 第 1 步由旧径向渐变改为 `drawDemoFrame`（渐变 + 对角斜纹 + 场地外框 18 环 halo/描边，随后场地覆盖框内区域）。
  - **验证/构建**：新增 `TestDemoFrameRingAlpha`（d=0→0.89、d=5 衰减、远端→0）；`gofmt`、`go vet`、`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1` 通过；`native\build\RBEditor.exe` 12,391,936 B（SHA-256 `939F2CA047D8E3CB2F45D36447C99E0FAAF8DFF0706B437BD829895F7B1E13BC`）；`demo-shots.ps1` 重拍 `parity\p12\01..13`，03 可见全屏斜纹背景与场地外沿蓝色描边/光晕。

- 2026-12-20 v2.9.1（修复「击中特效不会消失」）：
  - **根因**：v2.9 的 `drawDemoFrame` 每帧调用约 660 次 `DrawLine` 画斜纹，D2D 路径几何创建开销导致帧耗时暴涨；`demoTick` 的 `dt>200ms → 16ms` 钳制使谱面进入慢动作，0.46s 的命中特效（爆炸帧 + JUST 浮字）按动画时钟不前进而在画面上越积越多；另外暂停/演奏完成时 `animT` 冻结，未清掉的最后一批特效会永久留在暂停遮罩/完成画面下。
  - **修复**：① `drawDemoFrame` 改为 `demoFramePixel`（精确 shader_3 framePass 公式）按物理像素一次性烘焙成缓存位图，每帧只 `DrawImage` 一次；② 暂停时清空 `d.fx`；演奏完成结算命中后清空 `d.fx`；③ `drawDemoFx` 仅在 `phase==demoPlaying` 绘制。新增 `TestDemoFxExpiresAndPauseClears`。
  - **验证/构建**：`go test ./internal/ui/ -run 'TestDemo|TestSlide' -count=1`、`go vet` 通过；`native\build\RBEditor.exe` 12,395,008 B（SHA-256 `DF69F2622A48EB17FCE5D789047402F8A78C6790BBEC9AA667713C4445E99BDB`）；`demo-shots.ps1` 重拍 13 张：09 正常显示完成卡片（39 连击）且无残留特效，10 重播 2.0s 无拖影，12 暂停画面干净。

- 2026-12-20 v3.0（shader_3/4 clearState/clearMix 接入）：
  - **反推**：`ScoreState::clearZoneActive`（so 0x97c08）判定 `10·(3a+2b+c) ≥ 21·total`（JUST/GREAT/GOOD 权重 3/2/1，70% 权重线；且 total≠0、mode=0、未失败）。`frame()` 0x66b68–0x66c8c：clearZoneActive 时 `clearMix` 以 1.0/s 上升，否则以 1.0/s 下降并夹在 0..1。`shader_3` clear 合成：`ink = clearSample.rgb + default.rgb·(1−clearSample.a)`，dark 面板再 ×0.65；`shader_4` 用 clearMix 在 default↔clear 间线性混合。
  - **实现**：`demoState` 新增 `clearMix`；`clearZoneActive()` 按自动演奏每次命中 JUST 计权（`hitIdx*30 ≥ noteCount*21`）；`demoTick` 按真实 dt 以 1.0/s 升降；`demoSeek` 直接置 0/1，`restartDemo` 复位 0。`demoInstallClearBg` 启动时解码 `gm_bg_classic_default/clear`（素材 00_Share）预合成 `gm/gm_bg_classic_clear_comp`，`drawDemoCourt` 按 clearMix 用 `DrawImageOpacity` 与 default 交叉淡入，保留 ×0.65 暗化与内描边。
  - **验证/构建**：新增 `TestDemoClearZoneActive`（60% false、70% true、total=0 false）；测试/vet 通过；exe 12,399,104 B（SHA-256 `A3F7F41010093C7ED15D7A02D6776157FE559DA75498C461B2F94ED2F3F6A8C1`）；重拍 parity p12，08（11.39s）可见 clear 金色背景已淡入。
