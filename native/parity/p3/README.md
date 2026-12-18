# P3 音频引擎 — 验收记录（M3 引擎部分）

## 范围与文件

| 文件 | 内容 |
| --- | --- |
| `internal/audio/decode.go` | `DecodeAudio`：M4A/AAC-LC（`github.com/tphakala/go-m4a/aacm4a`，纯 Go 无 cgo）与 WAV（PCM 8/16/24/32、float32/64）；`PrepareAudio` / `PrepareDecoded` 一次产出 PCM + 时长 + 波形 + 频谱 |
| `internal/audio/waveform.go` | `BuildWaveform` 逐行移植 `waveform.ts`（100 桶/秒、2048–16384 桶、4096 采样步长、`min/max` else-if 语义） |
| `internal/audio/spectrum.go` | `Downsample` / `AnalyzeBands` / `AnalyzeWorker` 逐行移植 `spectrum.ts` 与 `workers/spectrum.worker.ts`；FFT 旋转因子、输入窗、每次写回都按 `Float32Array` 舍入，三频段能量/颜色/95 分位参考值与 TS 逐位一致 |
| `internal/audio/clicks.go` | `ClickBuffer`：own=1200Hz / supplement=900Hz，长度 `floor(sr*0.035)`，`sin * exp(-i/(len*0.22))` |
| `internal/audio/engine.go` | `Engine` 状态、设置项、音量/延迟/倍速/打击音开关、`NewEngine`（打开 WASAPI）、`State()`、`RenderedFrames()` |
| `internal/audio/transport.go` | `Play` / `Pause` / `Seek` / `Nudge` / `ScrollTo` / `Resync` / `StopPlayback` / `NowMS`（平滑时钟）与 `startScheduler` |
| `internal/audio/mixer.go` | 按输出帧混音：BGM 线性重采样（1x 且采样率相同则逐样本直通）、music/hit 双路增益平滑、打击音按帧精确叠加、50ms 迟到丢弃、1.5s 提前窗口等价语义 |
| `internal/audio/wasapi_windows.go` | IMMDeviceEnumerator → IMMDevice → IAudioClient（共享模式，50ms 缓冲失败回退设备默认）→ IAudioRenderClient；独立 OS 线程事件拉取，输出 float32/int16/int32 |
| `internal/audio/*_test.go` | 解码、点击音、传输/混音/排程、增益平滑、真实设备冒烟、TS oracle 对拍 |

## App.tsx 行为映射

| 上游（App.tsx / hitSound.ts） | 原生引擎 |
| --- | --- |
| `CLIENT_LEAD_MS = 1500`；`duration = max(0, buf.duration*1000-1500)` | `ClientLeadMS`；`PrepareDecoded` 同一公式 |
| `play()`：`playStartRef = offsetRef`；BGM 起点 `min((offsetRef+1500+delay)/1000, buf.duration)`；`started = currentTime + 0.02`；BGM 与打击音共用起点 | `Play()` → `startBgmLocked` / `startSchedulerLocked`，起点 `renderFrame + round(0.02*devRate)` |
| `pause()`：停排程、停 BGM、`offsetRef = playStartRef`、`pushNow(playStartRef)` | `Pause()` 完全一致（含“暂停回到本次播放起点”的既有行为） |
| `seek(ms)`：若在播先 pause；设 `offsetRef/now`；若之前在播 `setTimeout(play,0)` | `Seek(ms)`：在播时直接以新位置续播，对外仍为播放态 |
| `nudge(delta)`：`target = clamp(now+delta, 0, duration>0?duration:Inf)`；重置平滑时钟；在播时 `playStart=target` 并 80ms 防抖 resync | `Nudge(delta)` 同公式、同 80ms 防抖 |
| `scrollBy`：`target = max(0, now - deltaY*3*msPerPx)`；在播时 140ms 防抖 resync | UI 算好 target 调 `ScrollTo(target)`，引擎做 140ms 防抖 |
| 倍速变化 → 60ms 防抖 resync；延迟变化 → 160ms 防抖 resync；`changeDelay` 夹 -5000..5000 取整 | `SetRate` / `SetDelay` 同防抖与夹取 |
| `hitSound` 变化 → 全关停排程；否则在播时 `startScheduler(ctx, smoothRef.pos, currentTime+0.02)` | `SetHitSound` / `ToggleHitSound` 同语义（用当前 `smPos` 与 `renderFrame+0.02`） |
| `tick()`：`pos = sm.pos + (perfNow-sm.perf)*rate`；`>500ms` 用 DSP 位置校准，`|drift|>120` 直对齐，否则 `*0.25` | `NowMS()` 同公式；DSP 位置 `offsetRef + (ctxTime - startAt)*1000*rate` |
| `resync()`：以 `offsetRef` 重起 BGM 与排程，不改 `offsetRef` | `Resync()` 同 |
| `stopPlayback()`：停排程/停 BGM/`offsetRef=playStart=0` | `StopPlayback()` 同 |
| `musicVol/hitVol` 独立 GainNode，`setTargetAtTime(target, now, 0.01)` | 每帧 `gain += (target-gain)*(1-exp(-1/(0.01*sr)))` |
| 排程：`started + (t-offset)/1000/rate`；AHEAD 1.5s；LATE 50ms | 转为绝对输出帧 `evStartFrame + round((t-offset)/1000/rate*devRate)`；混音循环只消费本块内到期事件，迟到 >50ms 丢弃 |
| `hitSoundEvents(notes, enabled)` | 直接复用 `internal/chart.HitSoundEvents`（P2 已与 TS 对拍） |

## 对拍与测试结果

运行：
```
cd native
go test ./internal/audio/ -count=1 -v
$env:RB_AUDIO_DEVICE_TEST='1'; go test ./internal/audio/ -run TestWASAPIDeviceSmoke -count=1 -v
go test ./internal/chart/ ./internal/rb/ -count=1
go vet ./internal/...
```

### 1. 波形 / 频谱 TS Oracle（逐位一致）
夹具：`parity/p3/fixtures/audio-oracle.json`（由 `parity/p3/ts-audio-oracle.test.ts` 用上游 `spectrum.ts` / `waveform.ts` 直接跑出）。

| 用例 | 波形 | 降采样/帧 | 频谱颜色 | 能量最大偏差 | reference |
| --- | --- | --- | --- | --- | --- |
| sr=44100, 2s | 4096 值全部 bit-exact | factor 4 / 42 帧 | 0 处不一致 | 0 | 127.346923828125 一致 |
| sr=44100, 2s, 显式 123 桶 | 246 值全部 bit-exact | — | — | — | — |
| sr=12000, 1s | 4096 值全部 bit-exact | factor 1 / 22 帧 | 0 处不一致 | 0 | 165.941650390625 一致 |
| sr=8000, 300 采样（短样本） | 600 值全部 bit-exact | factor 1 / 0 帧 | 空 | 0 | 1 一致 |

### 2. 解码
- 合成 WAV PCM16 双声道解码逐样本通过。
- 真实谱包 `E:\下载\动感弹珠 rb 谱面\RBHOT AC colette PACK\532nm.rb`（K2）：
  - bgm 1,561,439 字节 → 44100Hz / 2 声道 / 4,314,112 帧 / 97.826s，解码约 0.2–0.3s；
  - 编辑器时长 `96325.668ms`（= 97825.668 − 1500）；
  - 波形 9783 桶（`clamp(round(97.8257*100), 2048, 16384)`）；
  - 频谱 2105 帧、reference=105.8083。

### 3. 传输 / 排程 / 混音（headless 确定性测试，注入假时钟与按帧混音）
- 起播 20ms 延迟（960 帧 @48k）静音，第 960 帧精确落在 `(offset+1500)/1000` 秒源样本；暂停后混音全 0。
- 平滑时钟：600ms 时 `pos=900`、`dspPos=780`、`drift=-120`（不触发 >120 直对齐）→ `pos=870`。
- BGM 播完自动 `playing=false`（`src.onended` 语义）。
- 打击音排程：0ms own、50ms supplement、100ms 红蓝双押合并为单次 own，事件帧 `960 + round(t/1000*48000)` 处 PCM 与 `ClickBuffer` 逐样本一致；两击之间静音段无残留；Pause 立即停所有 click。
- 倍速 0.5x + resync：每输出帧前进 0.5 源采样（线性插值验证）；平滑时钟按 0.5 推进。
- 延迟 200ms：BGM 起点后移 200ms（96000 样本）而排程仍按 offsetRef 对齐。
- Nudge：clamp 到 `[0, duration]`、重置平滑时钟、改 playStart；ScrollTo 同步 offsetRef/playStart/平滑时钟，resync 后 BGM 对齐。
- 增益平滑：`music=0` 后 20ms（2τ）增益 `exp(-2)`，输出与理论值一致。
- 打击音开关：`toggleSideSound` 一侧开/再点全关/开另一侧自动关原侧，与上游一致。

### 4. 真实 WASAPI 输出冒烟（本机默认设备）
- 设备混音格式：48000Hz 32-bit float（共享模式）。
- `Play()` 500ms 后：`renderFrame=26400`，`playing=true`，`NowMS≈495.4ms`，`Pause()` 后停止；无 COM 调用失败。
- 设备打开失败不会崩：错误记录在 `State().DeviceErr`，解码/波形/频谱仍可用。

## 已知差异与边界
- **AAC 解码精度**：纯 Go AAC-LC 解码器输出 S16 PCM 再转 float32（`/32768`），Chromium FFmpeg 直出 float；听感一致，PCM 低位可能有个别 LSB 差异。真实抽样 92 个可解析 `.rb` 的 bgm 全部是 M4A AAC-LC；HE-AAC 会被解码器拒绝并返回错误。
- **格式范围**：支持 M4A/AAC-LC 与 WAV。上游编辑器没有独立音频导入入口，音频只来自 `.rb`/`.rbproj`（即 M4A），因此未引入 MP3/OGG 解码器；如后续确需可直接在 `DecodeAudio` 增加纯 Go 解码分支。
- **重采样**：源采样率与设备一致且 1x 时逐样本直通；不一致或 0.5x 时用线性插值（WebAudio 使用更高质量插值）。事件/位置时间轴不受影响。
- **时钟基准**：`ctx.currentTime` 用“已提交输出帧 / 设备采样率”，不扣除设备缓冲延迟；WebAudio 同样按渲染时钟而非扬声器实际出声时刻。
- **排程实现**：上游是 250ms 间隔 pump + `AudioBufferSourceNode.start(when)`；原生在混音循环里按绝对输出帧叠加，提前量/迟到丢弃规则与可听时间点一致，且没有定时器抖动。
- **接口衔接 P4/P5**：波形/频谱数据已与 TS 逐位一致；把波形条与频谱条真正画到界面并做截图 diff 属于 P4/P5 的绘制工作（本阶段交付数据与引擎）。封面 2x 缩放逻辑已在 P2 `rb.ResizeCover` 实现，绘制与对话框在 P6。

## 复跑 Oracle
1. 复制 `native/parity/p3/ts-audio-oracle.test.ts` 到 `web-src/src/parity_audio.test.ts`；
2. `cd web-src && npx vitest run src/parity_audio.test.ts`（写出 `native/parity/p3/fixtures/audio-oracle.json`）；
3. 删除临时文件，`cd native && go test ./internal/audio/ -run Oracle -v`。