# P2 数据与逻辑层 — 验收记录（M2）

## 范围
- `native/internal/chart/`：13 个纯逻辑模块（project / placement / notes / selection / boxSelect / chainPlan / chainSelect / clipboard / slideEdit / bpmEdit / snap / grid / geometry）全部移植。
- `native/internal/rb/`：格式层 13 个模块（blowfish + table + keys / zip / rbff / rbffEncode / random / toEditor / package / packageWrite / cover / export / projFile / validate）全部移植，零第三方依赖。

## 测试
```
cd native
go test ./internal/chart/ ./internal/rb/
go vet ./internal/chart ./internal/rb
```
- `internal/chart`：`chart_test.go` + `chart_logic_test.go`，覆盖上游 10 个纯逻辑 TS 测试文件的断言。
- `internal/rb`：`rb_test.go`（移植 blowfish / rbffEncode / random / toEditor / validate / projFile / exportRb 的断言）、`pkg_test.go`（封面 Lanczos 缩放、info plist 带/不带 BOM 解析、导出包→`LoadRbPackage` 读回）、`oracle_test.go`（与上游 TS 实现逐字节/逐值对拍）。

## TS Oracle 对拍（可复跑）
`native/parity/p2/fixtures/oracle.json` 由上游 TS 源码直接运行生成：
1. 把 `native/parity/p2/ts-oracle.test.ts` 临时复制为 `web-src/src/parity_oracle.test.ts`；
2. `cd web-src && npx vitest run src/parity_oracle.test.ts`（会写出 `native/parity/p2/fixtures/oracle.json`）；
3. 删除临时文件后运行 `go test ./internal/rb/ -run TestOracle -v`。

对拍结果（全部通过）：
| 项目 | 结果 |
| --- | --- |
| Blowfish 加密（K1/K2 × 6 种长度） | 十六进制逐字节一致 |
| info plist XML（含日文、`& < >` 转义、BOM、13 键顺序） | 逐字节一致 |
| `encodeRbff`（top / long / slide 路径 / random / vo / plain / raw flags / chain / reflect / 多 BPM） | 逐字节一致 |
| `parseRbff` + `chartToNotes(seed=7)` + `markSim` / `chartChains` / `chartLinks` | 值一致（Go 与 TS 解出的结果做深比较） |
| `assignRandomLanes`（seed 42 / 7 / 0，含链、随机链、配对） | 值一致 |
| `validateChart` 错误/警告列表 | 逐条文字一致 |
| `buildGrid` / `barAt` / `bpmAt` / `snapStepMs` / `snapTime` | 值一致 |
| `planChain` / `copyNotes` / `pasteNotes` / slide 编辑 / 打击音事件 / 框选 / 链候选 / 几何轨道 x / placement / bpmEdit | 值一致 |
| `exportPackage` 输出 zip（清零时间戳后）及每个条目载荷 | 逐字节一致（含 info、note_*、bgm、条目顺序、zip 头布局） |
| `saveProjectFile` 输出 zip | 条目顺序、头布局、大小逐字节一致；`project.json` 语义一致且长度相同 |
| `migrateProject` 三个迁移样例 | 值一致 |

### 已知非逐字节点（不影响兼容）
- **project.json 的 MNote 键序**：`JSON.stringify` 保留 JS 对象的属性插入顺序，上游不同代码路径构造出来的音符键序本身就不固定；Go 按结构体固定顺序输出（字段有无与上游完全一致、总长度相同）。`.rbproj` 由本程序读写，JSON 语义完全相同。
- `zipSync` 的 DOS 时间戳取当前时间（两端都如此，所以对拍时清零 10–13 / 12–15 字节）。
- 封面 `ResizeCover` 用两遍可分离 Lanczos（缩小按比例放宽核半径）输出 PNG，与浏览器 canvas `drawImage` 的像素重采样和 PNG 编码器不可能逐字节相同，只保证尺寸与观感一致。
- `ParseInfo` 对非数字文本复刻 `parseInt → NaN` 的上游行为（Go 侧 `math.NaN()`）。

## 其他发现
- 仓库内没有真实 `.rb` 样本；`TestLoadRbPackageRoundTrip` 用 `exportPackage` 现场生成合法 `.rb`（K2 加密）再走 `LoadRbPackage` 读回校验（key 识别、info、谱面、bgm、raw 原条目）。
- `ParseInfo` 已验证可处理带 UTF-8 BOM 的 `info` XML（`xml.Decoder` 在 `Strict=false` 下正常跳过 BOM）。