# P7 验收记录：文件外壳与播放交互（2026-12-18）

产物：`..\..\build\RBEditor-P7.exe`（纯 Go，无 WebView2 / 浏览器内核，约 5.9 MB）。

## 本轮替换掉的占位

此前 P5 运行版点「文件 → 新建/导入/打开工程/保存/导出」会弹出「文件外壳功能将在 P7 阶段接入。」。P7 已把五项全部换成真实原生流程，并接入音频引擎与设置持久化。

## 已实现

- **原生文件对话框**（`internal\win32\dialog.go`，comdlg32 `GetOpenFileNameW` / `GetSaveFileNameW`）
  - 保存工程：标题「保存工程」，过滤器 `RB 工程 (*.rbproj)`，默认扩展名 `.rbproj`
  - 导出 .rb 谱面：标题「导出 .rb 谱面」，过滤器 `RB 谱面 (*.rb)`，默认扩展名 `.rb`，覆盖前提示
  - 导入 .rb / 打开工程：`RB 谱面 (*.rb)` / `RB 工程 (*.rbproj)`，记住上次目录
- **工程与数据流**（`internal\ui\project.go`）
  - 新建：确认未保存后重置为初始工程；导入 `.rb`：走 `rb.LoadRbPackage`、解图/解密、三难度载入、保留原始条目作为导出基底（`COPY_ONLY_ENTRIES`）
  - 打开 `.rbproj`：恢复三难度谱面、歌曲信息、封面、keyName、base、音频；保存 `.rbproj`：写 v2 JSON + 音频/base 原始条目（临时文件 + rename 原子写）
  - 导出 `.rb`：按网页版规则聚合校验（error 阻断；warn 与缺项用原生弹窗列出并确认），`rb.ExportPackage` 生成；无原始条目时给出缺 `pre / title_* / artist_*` 警告；无音频且无 raw 时提示「导出需要音频或一个原始 .rb 包」
  - 未保存确认：新建/导入/打开前「当前工程有未保存的修改，继续会丢失。确定继续？」；关闭窗口「当前工程有未保存的修改，确定要退出吗？」；取消保存不丢脏标记，保存成功清除
  - toast：右下角自绘，成功「已保存到 <path>」3.6s，失败红色 8s 并自动换行
  - 命令行/文件关联入口：`RBEditor-P7.exe <path.rb|.rbproj>` 直接打开，失败 toast「打开失败：…」
- **音频与波形/频谱**（异步 `audio.PrepareAudio`，goroutine + epoch 单槽丢弃过期结果）
  - `Tick()` 每 16ms 推进引擎时钟、回收音频结果、更新 `State.HasAudio/Duration/Waveform/Spectrum`、调用 `engine.SetAudio/SetNotes`、维护 toast 过期与设置自动保存
  - 真实谱包 `∞=Inftrumental=.rb`：曲名 `∞=Inftrumental=`、时长 `01:58.803`、全区域彩色波形/频谱正常（`p7-import.png`）
- **运输条与工具栏交互**（`internal\ui\transport_click.go` 等）
  - 播放/暂停（无音频时不动作；暂停回到播放起点；播放前 `SetNotes`）、倍速 `1x ↔ 0.5x`、延迟数值内联编辑（点击全选、数字/`-`、Backspace/Delete、Enter/Tab 提交、Esc 取消、失焦提交、clamp -5000..5000）、seek 条点击/拖动（播放中自动续播）、小节号按当前位置动态 `#N`、时间显示总时长
  - 音乐/打击音音量滑杆（0–100 整数，拖动实时 `engine.SetVolumes`）、表头 1P/2P 喇叭打击音切换（只开一侧 / 点已开一侧全关）、头部 48px 不放置音符
  - 快捷键：`Space` 播放/暂停、`Ctrl+O` 导入、`Ctrl+Shift+O` 打开工程、`Ctrl+S` 保存、`Ctrl+E` 导出、`Ctrl+N` 新建；`←/→`、`Shift+←/→`、滚轮改用 `engine.ScrollTo/Nudge` 同步时钟
- **菜单栏曲名与未保存圆点**（`menubar.go`）
  - 有歌曲标题时在难度页签左侧显示，最大宽 340px，超长省略；脏状态在曲名右侧 6px `#ffb54a` 圆点（`p7-dirty.png`）
- **设置持久化**（`%AppData%\RBEditor\settings.json`）
  - 字段 `zoom / showRandom / splitTop / musicVol / hitVol / delay`，默认值与范围按网页版 localStorage；`Rate / ShowGrid / HitSound` 按上游不持久化

## 验证

| 项目 | 结果 |
| --- | --- |
| `go build ./...`、`go vet ./internal/... ./cmd/...` | 通过 |
| `go test ./internal/audio/ ./internal/chart/ ./internal/rb/ ./internal/ui/ -count=1` | 全部通过 |
| `TestP7SettingsRoundTrip` / `TestP7SongNameAndBase` | 通过 |
| `TestP7ImportSaveOpenExportFlow`（合成工程：导入→编辑→保存→重开→导出→重导） | 通过 |
| `RB_P7_SAMPLE=<真实谱包> go test ./internal/ui -run TestP7RealPackageFlow` | 通过 |
| `RB_P7_AUDIO_E2E=1 RB_P7_SAMPLE=<真实谱包> go test ./internal/ui -run TestP7PlaybackWithEngine`（静音 WASAPI 引擎：播放/暂停/seek/0.5x/延迟/音量/打击音） | 通过（1.24s） |
| `go run ./parity/p5/scriptcheck` | 47 项全部 PASS（未回归） |
| 真实窗口截图 `capture-native-p7.ps1` | `p7-import.png`（真实谱包打开）、`p7-dirty.png`（加音符后出现橙点） |

## 已知边界 / 留给后续

- 原生 `OpenFileDialog/SaveFileDialog` 已按 x64 `OPENFILENAMEW` 布局实现并由单测覆盖命令路径，但**尚未在真实 GUI 中人工点击对话框**（自动发送快捷键受前台窗口限制）；P8 人工验收时补一次实际点击。
- 菜单「编辑 → 歌曲信息 / 设置封面」仍是占位弹窗，导出前校验也暂用原生弹窗列表而非网页版自绘对话框 —— 属于 **P6**。
- 工具栏「下落速度」的数字输入 / 分音下拉尚未接线，属于 P6 自绘输入控件范围。
- 保存每次都会弹另存为（沿用旧 WebView2 外壳行为，不记住上次保存路径）；取消保存不清脏标记。
- 本机部分旧谱包因 `rb.LoadRbPackage` key 不匹配导入失败（如带 `[数字]` 后缀或「音乐弹球Ver.」文件）；属于既有格式层兼容范围，与网页版是否一致待 P8 核对。
## P7.1 谱包兼容：明文包 + 加密分类（2026-12-18）

用户反馈「很多谱面提示需要 key」。用 `parity\scan` 对 `E:\下载\动感弹珠 rb 谱面` 全库 1972 个 `.rb` 分类：

| 形态 | 数量 | 说明 |
| --- | --- | --- |
| K1 官方加密 | 120 | 原本可导入 |
| K2 官方加密 | 507 | 原本可导入 |
| **未加密明文包** | **963** | 旧版判为 “bad trailer”，是「需要 key」的主要来源 |
| RBHOT 私有容器 | 382 | `=RBHOT=` 头，算法未公开，无法解密 |

结论：`internal\rb\blowfish.go` 的 K1/K2 实现与 `LingFeng-bbben/reflect-beat-plus-rb-format` 文档**完全一致**，缺 key 不是根因，真正原因是把明文包当成了坏包。

实现（纯新增，官方加密路径零改动）：
- `internal\rb\entry.go`：`LooksLikePlainEntry`（RBFF / `<?xml` / BOM+`<?xml` / `ftyp` / PNG / ID3 / OggS / ZIP magic）、`IsRbhotContainer`、`detectEncryption`（先用 note_bas/med/har 试 K1/K2 解出 RBFF，再看条目是否明文，最后认 `=RBHOT=`）、`decodeEntry`（明文直返；混合包解密失败时回退明文）、`encodeEntry`（key 为空则原样写入）。
- `package.go`：新增 `ErrRbhotEncrypted` 与 `RbPackage.Plain`，`LoadRbPackage` 按三形态分派。
- `export.go`：5 处加密写入改为 `encodeEntry`，明文包导出仍是明文（round-trip 保真）。
- `proj_file.go` / `ui\project.go`：`.rbproj` 的 keyName 接受 `K1`/`K2`/`""`。
- 测试：`internal\rb\entry_test.go`（合成明文包 载入/导出/`errors.Is` 拒绝 RBHOT/key 文案 + `RB_PLAIN_SAMPLE` 门控真实包）。

全库复测（`go run ./parity/loadstat`）：**导入成功 1589 / 1972（80.6%）**，音符合计 2,867,275；失败 383 = 380 个 RBHOT + 3 个 RBFF v7 老格式（上游网页版同样解析为 0 音符）。

## P7.2 明文包 bgm 解码修复（2026-12-18）

明文包导入后大量报 `audio: 解码 M4A 失败: go-aac/pcm: corrupt stream: channel element 1.3 is not allocated`，无波形也无法播放。

根因：这些 bgm 由其它编码器压制，每个 raw_data_block 的首个通道元素带非 0 的 `element_instance_tag`（CPE tag=3，首字节 `27`），而 go-aac 只按 tag 索引 `d.che[elemType][elemID]`，tag≠0 直接判错。容器参数与可解码包完全相同（esds ASC 均 `12 10` = AAC-LC/44.1k/双声道），与容器无关。

修复：`internal\audio\aacfix.go` 的 `NormalizeAACElementTags`，解码前解析 MP4 `stbl`（`stsz`/`stsc`/`stco|co64`/`stsd=mp4a`）枚举每个 access unit 的偏移，把首个通道元素（类型 0/1/3）的 4 位 tag 清零，等价改写、不改音频内容；tag 本来就是 0 时返回原字节（零拷贝）。`decodeM4A` 入口统一调用。

验证：
- 抽样 4 个目录各 15 个：VOLZZA 12/12、groovin!! 15/15、初代 15/15、音楽弾球 15/15、special 15/15 全部解码成功。
- 与 ffmpeg 交叉校验 `ANTI-HERO.rb`：时长 99.846s（ffmpeg 99.85s）、RMS **-10.94 dBFS**（ffmpeg astats -10.939640）、左右声道差异 RMS 0.141（非双声道复制）。
- 界面截图 `p72-plain-audio.png`：全宽波形/频谱正常，运输条 `01:38.346`（= 音频 99.846s − `ClientLeadMS` 1.5s，与网页版一致），无错误 toast。
- `go test ./internal/audio/ -count=1` 通过。

产物：`build\RBEditor-P7.2.exe`（5,918,208 字节）。

## 已知边界（本轮结论）

- **RBHOT 私有容器（382 个）无法支持**：`=RBHOT=` + `8a 43 <id> 42 86` + base64，长度保持、熵 7.77；已穷举 9 种候选口令 × MD5/SHA256/raw × RC4/AES-128/192/256 CTR/CFB/OFB × 多 IV × Blowfish-CTR，全部失败，判断为分发方私有实现。程序会给出明确提示，请改用同名未加密谱包（目录名去掉 `(Encrypt)` 的那份）。
- **RBFF v7 老格式**：已在 P7.3 支持（见下节），不再解析为 0 音符。

## P7.3 RBFF v6/v7 旧布局支持（2026-12-18）

用户反馈「0 音符这种能否修复，网页版兼容性不行」。3 个包（`RBHOT AC 初代 PACK\Shiny Sky.rb`、`サマータイム！！.rb`、`RBHOT AC SPECIAL PACK\Survival games (DiGiLIVE Ver.)` 等）是**版本 7 的旧 RBFF 布局**，网页版与旧原生版都按现代布局解析，所以读出 0 音符。

反向确认布局（参考 ReflecBeatPlus 反编译文档 `RbffChartNote`：40 字节小端定长记录）：

| 偏移 | 类型 | 含义 |
| --- | --- | --- |
| +0x00 | int32 | tA 音符出现时间（可为负） |
| +0x04 | int32 | tB 飞行时长，命中时间 = tA + tB |
| +0x08 | int16 | 音符编号（等于下标） |
| +0x0a | int16 | 所属链起始编号，-1 表示无 |
| +0x0c | int8 | 同批出现里的到达序号 0..4 |
| +0x0d | int8 | 目标个数 0..8 |
| +0x0e | int16[8] | 目标音符编号，未用为 -1 |
| +0x1e | int8 | 0 = 1P（红）/ 1 = 2P（蓝） |
| +0x1f | int8 | 0 普通 / 1 链尾 / 2 侧向对象 |
| +0x20 | int8 | 长按标记 |
| +0x22/+0x24 | int16 | 链链接 / 链伙伴 |

头部 32 字节：magic、version、8 字节保留、bpm(f32@16)、音符数(u32@20)、endTime(i32@24)。校验：`32 + 音符数 × 40` 与条目长度**完全相等**（9232 / 20272 / 29232 三档均整除）。

实现：
- `internal\rb\rbff.go`：`ParseRbff` 在 version 6/7 时转 `parseRbffLegacy`（常量 `RbffLegacyHeaderSize=32`、`RbffLegacyNoteStride=40`），旧布局不含轨道号与长按长度，`Position` 置 0xffff，交给既有的「version ≤ 11 → 随机轨道」路径（与网页版对旧版本的规则一致）。
- `internal\rb\rbff_encode.go`：导出时版本 < 12 一律升级到 13。否则会写出「版本号是 7、内容却是现代布局」的包，重新导入解析不出（本轮实测踩到，已修）。
- 测试 `internal\rb\rbff_legacy_test.go`：合成 v7 头/记录 `TestParseRbffLegacyLayout`、截断保护 `TestParseRbffLegacyTruncated`、转编辑器模型 `TestLegacyNoteToEditor`、真实包 `RB_V7_SAMPLE=<rb> go test ./internal/rb -run TestLegacyRealPackage`。

结果（三个包全部可打开，音符数 理论值/实际值一致）：

| 谱包 | Basic | Medium | Hard |
| --- | --- | --- | --- |
| Shiny Sky | 230 | 506 | 730 |
| サマータイム！！ | 240 | 400 | 560 |
| Survival games (DiGiTAL LiVE Ver.) | 322 | 596 | 722 |

验收：`p73-v7-shiny.png`（Shiny Sky，BPM 148，全区域波形）、`p73-v7-survival.png`（Survival games，BPM 152，双侧音符）；`RB_P7_SAMPLE=<v7 包> go test ./internal/ui -run TestP7RealPackageFlow` 通过（导入→保存→导出→重导）。

已知取舍：旧布局没有长按长度与侧向路径，长按标记（+0x20）与侧向对象（+0x1f==2）暂按普通音符呈现，避免凭空画出长度错误的条；时间、颜色（1P/2P）、目标关系完整保留。

