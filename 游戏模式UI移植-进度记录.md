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
  - [ ] 音符朝向（orientation 参数）与拖尾、`wallSpark`、`bigBangPuck`、`switchLongMarker` 等待 v2.2 对照 `buildSceneSnapshot` 接入
- [ ] **v2.1 场地/判定线/背景 post**：`gm_frm_*` 边框、`judgmentLine` shader 公式、`shader_3/4` 背景 clear 混合
- [ ] **v2.2 全量 sceneElement**：`buildSceneSnapshot` 里每个元素的坐标/尺寸/颜色/生命周期从 `.so` 补齐（JR、大爆炸、switch 长按、滑条节点、wallSpark 等）
- [ ] **v2.3 HUD/判定层**：`shader_8/9` + `gmParts2` 数字/判定字（JUST/GREAT/GOOD/MISS）、连击、分数、.Reflec Gauge、完成画面
- [ ] **v2.4 像素对照验收**：按帧对比官方素材/公式输出，输出验收报告

## 五、已知风险 / 待确认

1. `explosionRed/Blue` 的 `spriteVariant` 与 `glowStrength`（帧索引 = clamp(int(glowStrength·24),0,23)）的来源参数需从 `buildSceneSnapshot` 核实；v2.0 先按 `variant=0` 映射命中动画。
2. `gmParts1/2` 图集在 GL 里是否翻转 V：现有 `pocket()` 烘焙（`tp_bake.py`）按左上原点直接取矩形并通过真机对照，沿用同一约定。
3. 加法混合（shader 输出 `vec4(rgb*alpha, 0)`）在 Direct2D source-over 下以「累积 RGB + 覆盖率 → 直通 RGBA」预烘焙近似（与 v1.11.0 pocket 烘焙同法）；后续如需精确加法，再评估 D2D 效果/合成层。
4. `shader_2` 的 `judgmentLine` 是逐像素指数函数，屏幕全宽长条，后续用预烘焙 1D LUT 或分段贴图实现。

## 六、变更记录

- 2026-12-19：创建文档；开始 v2.0（classic 素材入库 + `gameskin` 包 + 演示模式接入）。
- 2026-12-19 v2.0 阶段一：8 张 classic 图集入 `native/internal/assets/gm/`；`internal/gameskin` 完成 `shader_2` 的 `sprite()/parts()/teamRect()` 采样与 pocket/puck/longCap/effect/explosion 烘焙公式；`ui/gm_demo.go` + `demo.go` 接入背景/口袋/音符头/长按帽/命中爆炸，旧 `parts/*` 保留回落；修复黑底不透明爆炸图集被误当 alpha 贴图的黑方块问题（纯加法层改为 `addRGB` + `alpha=max(rgb)`）；测试与截图全过。坑：`gm_red_classic/gm_blue_classic/gm_eff` 是 A=255 黑底图，必须按 shader 的 `vec4(rgb,0)` 加法语义处理，不能按 alpha 覆盖。
- 2026-12-19 v2.0 阶段一修正：修复「速度」误用 `engine.SetRate` 导致整曲/音频变速的问题——歌曲与谱面时钟固定 1.0x，速度只作用于音符飞行（`start=hit−baseFly/speed`，间距按倍率放大）；演示面板上下留空各减 20%（顶 46→36.8、底 56→44.8，均属编辑器 UI 布局，未改 `.so` 场地常数）；构建 `RBEditor.exe` 12,322,304 B（SHA-256 `EEB567FEC7C6DC816E77E101E40E131BFB9C2558BB9D9CF6FE510F7B12B3D31F`），重拍 `parity\p12\01..13`。
- 2026-12-19 v2.0 ribbon/dome 移植：`internal/gameskin` 新增 `RibbonBody/RibbonDome` 覆盖 shader_2 `ribbon()` 全部元素（chainBeam/longHoldBeam/verticalLongBeam/slideRibbon/switchLongOn/Off），端帽 116×54u 与 shader 同公式；`demo.go` 长按光带与 slide 光带改用官方条带+端帽，长按尾珠改官方 puck；`gm_demo.go` 新增 `gmDrawRibbon`；`TestRibbonBake` 新增；全量测试通过；构建 `RBEditor.exe` 12,336,640 B（SHA-256 `C6DA69CBC8902D6BBB8A09BCF0AAA2AA00402BDC1C470D5D3752BE0831E5D466`），重拍 `parity\p12\01..13`。