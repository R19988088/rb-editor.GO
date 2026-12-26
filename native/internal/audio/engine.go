package audio

import (
	"math"
	"sync"
	"time"

	"rbeditor/internal/chart"
)

// ClientLeadMS 是上游的客户端提前量：音频前 1.5 秒只用于提前起播，不计入编辑器时长。
const ClientLeadMS = 1500.0

// LoadedAudio 是一次解码 + 波形 + 频谱分析的结果。
type LoadedAudio struct {
	Decoded    *DecodedAudio
	DurationMS float64 // max(0, decoded.Duration()*1000 - ClientLeadMS)
	Waveform   *Waveform
	Spectrum   *BandAnalysis
	// Display 是编辑器绘制专用的高分辨率波形（约 0.5ms/桶）；不影响 Waveform 的 oracle/工程语义。
	Display *Waveform
}

// PrepareAudio 解码字节并生成波形与三频段频谱（等价 applyAudio 的解码 + worker 分析）。
func PrepareAudio(data []byte) (*LoadedAudio, error) {
	dec, err := DecodeAudio(data)
	if err != nil {
		return nil, err
	}
	return PrepareDecoded(dec), nil
}

// PrepareDecoded 用已解码 PCM 生成完整 LoadedAudio。
func PrepareDecoded(dec *DecodedAudio) *LoadedAudio {
	if dec == nil || dec.Frames == 0 || len(dec.Channels) == 0 {
		return &LoadedAudio{}
	}
	dur := math.Max(0, dec.Duration()*1000-ClientLeadMS)
	ch0 := dec.Channels[0]
	return &LoadedAudio{
		Decoded:    dec,
		DurationMS: dur,
		Waveform:   BuildWaveform(ch0, dec.SampleRate, 0),
		Spectrum:   AnalyzeWorker(ch0, dec.SampleRate),
		Display:    BuildDisplayWaveform(ch0, dec.SampleRate),
	}
}

// EngineState 是引擎对外可读的状态快照。
type EngineState struct {
	Playing    bool
	NowMS      float64
	OffsetRef  float64
	PlayStart  float64
	DurationMS float64
	Rate       float64
	DelayMS    int
	LeadMS     float64
	MusicVol   float64
	HitVol     float64
	HitSound   chart.SideSound
	DeviceRate int
	DeviceErr  error
}

// outputDevice 是平台音频输出设备的统一生命周期接口（WASAPI / SDL3 / 移动端原生后端）。
type outputDevice interface {
	start()
	stop()
}

type activeClick struct {
	samples    []float32
	startFrame int64
}

// Engine 是音频引擎：管理 PCM 数据、输出设备、传输状态机、打击音排程与平滑时钟。
// 语义对应 web-src/src/App.tsx 的 ctxRef/bufferRef/scheduler/tick/play/pause/seek/nudge/resync。
type Engine struct {
	mu sync.Mutex

	nowFn func() int64 // 纳秒时间源；测试可注入

	loaded   *LoadedAudio
	duration float64 // ms（= loaded.DurationMS）
	notes    []chart.MNote

	delayMs  int
	leadMs   float64 // 谱面 offset：谱面时间 0 对应的音频毫秒（默认 ClientLeadMS）
	rate     float64
	musicVol float64
	hitVol   float64
	hitSound chart.SideSound

	playing   bool
	offsetRef float64
	playStart float64
	nowMS     float64

	devRate     int
	devChannels int
	renderFrame int64 // 已提交给设备的输出帧总数（ctx.currentTime 的帧表示）
	deviceErr   error
	dev         outputDevice

	bgmActive      bool
	anchorFrame    int64 // 播放/调度时钟起点帧（offsetRef 对应的输出帧；负 offset 预卷时早于 bgmStartFrame）
	bgmStartFrame  int64
	bgmEndFrame    int64
	bgmStartSrcPos float64
	bgmRate        float64 // 起播时固化的倍速（改倍速后要等 resync 才作用到 BGM）

	smPerf   int64
	smPos    float64
	lastSync int64

	evActive     bool
	evOffset     float64
	evStartFrame int64
	evOrder      []chart.SoundEvent
	evNext       int
	activeClicks []activeClick
	clickOwn     []float32
	clickSupp    []float32
	// 游戏模式判定/UI 音效：独立于 hitSound 开关与 hitVol，不走 stopSchedulerLocked 清空。
	seClicks []activeClick
	seGain   float64
	// 辅助声道：0=循环（选曲 BGM），1=一次性（选曲预览）；独立于编辑器 BGM 与音效队列。
	aux [2]auxVoice

	musicGain float64
	hitGain   float64

	resyncTimer *time.Timer
	resyncSeq   int

	onPlaying func(bool)
	onAudio   func(*LoadedAudio)

	closed bool
}

// 设备不可用时（如单元测试）使用的默认输出参数。
const defaultDevRate = 48000

// newEngineCore 构造不启动 WASAPI 的引擎核心（headless / 测试用）。
func newEngineCore(devRate int) *Engine {
	if devRate <= 0 {
		devRate = defaultDevRate
	}
	e := &Engine{
		nowFn:       func() int64 { return time.Now().UnixNano() },
		leadMs:      ClientLeadMS,
		rate:        1,
		musicVol:    1,
		hitVol:      1,
		hitSound:    chart.SideSound{Red: true, Blue: false},
		devRate:     devRate,
		devChannels: 2,
		musicGain:   1,
		hitGain:     1,
		seGain:      1,
	}
	e.rebuildClicksLocked()
	return e
}

func (e *Engine) rebuildClicksLocked() {
	e.clickOwn = ClickBuffer(chart.SoundOwn, e.devRate)
	e.clickSupp = ClickBuffer(chart.SoundSupplement, e.devRate)
}

// NewEngine 创建引擎并使用当前平台默认的音频输出后端。
// Windows 桌面保留 WASAPI（共享模式，设备混音格式）；其他桌面平台走 SDL3 音频。
// 设备打开失败不会阻止引擎创建，错误可通过 State().DeviceErr 查询。
func NewEngine() *Engine {
	e := newEngineCore(defaultDevRate)
	h, f, err := openPlatformAudioDevice(
		func(out []float32, frames int) { e.mixInto(out, frames) },
		func(err error) { e.setDeviceErr(err) },
	)
	if err != nil {
		e.mu.Lock()
		e.deviceErr = err
		e.mu.Unlock()
		return e
	}
	e.attachDevice(h, f)
	return e
}

// NewEngineSDL 使用 SDL3 音频输出（Windows 为 WASAPI，Android 为 AAudio/Oboe，iOS 为 CoreAudio）。
// 这是跨平台统一入口：SDL3 负责设备/格式转换/低延迟缓冲，混音逻辑保持纯 Go 共用。
func NewEngineSDL() *Engine {
	e := newEngineCore(defaultDevRate)
	h, f, err := openSDL3AudioDevice(
		func(out []float32, frames int) { e.mixInto(out, frames) },
		func(err error) { e.setDeviceErr(err) },
	)
	if err != nil {
		e.mu.Lock()
		e.deviceErr = err
		e.mu.Unlock()
		return e
	}
	e.attachDevice(h, f)
	return e
}

func (e *Engine) attachDevice(h outputDevice, f deviceFormat) {
	e.mu.Lock()
	e.dev = h
	e.devRate = f.SampleRate
	e.devChannels = f.Channels
	e.renderFrame = 0
	e.rebuildClicksLocked()
	e.mu.Unlock()
	h.start()
}

// Close 停止输出设备并释放资源。
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	if e.resyncTimer != nil {
		e.resyncTimer.Stop()
		e.resyncTimer = nil
	}
	h := e.dev
	e.dev = nil
	e.playing = false
	e.bgmActive = false
	e.evActive = false
	e.aux[0] = auxVoice{}
	e.aux[1] = auxVoice{}
	e.mu.Unlock()
	if h != nil {
		h.stop()
	}
}

func (e *Engine) setDeviceErr(err error) {
	e.mu.Lock()
	e.deviceErr = err
	e.mu.Unlock()
}

// SetOnPlayingChanged 设置播放状态变化回调（在锁外调用）。
func (e *Engine) SetOnPlayingChanged(fn func(bool)) {
	e.mu.Lock()
	e.onPlaying = fn
	e.mu.Unlock()
}

// SetOnAudioChanged 设置音频加载/卸载回调（在锁外调用）。
func (e *Engine) SetOnAudioChanged(fn func(*LoadedAudio)) {
	e.mu.Lock()
	e.onAudio = fn
	e.mu.Unlock()
}

// State 返回当前状态快照。
func (e *Engine) State() EngineState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return EngineState{
		Playing:    e.playing,
		NowMS:      e.nowMS,
		OffsetRef:  e.offsetRef,
		PlayStart:  e.playStart,
		DurationMS: e.duration,
		Rate:       e.rate,
		DelayMS:    e.delayMs,
		LeadMS:     e.leadMs,
		MusicVol:   e.musicVol,
		HitVol:     e.hitVol,
		HitSound:   e.hitSound,
		DeviceRate: e.devRate,
		DeviceErr:  e.deviceErr,
	}
}

// RenderedFrames 返回已混音/提交的输出帧总数（设备时钟 renderFrame）。
func (e *Engine) RenderedFrames() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.renderFrame
}

// Audio 返回当前已加载的音频（可能为 nil）。
func (e *Engine) Audio() *LoadedAudio {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loaded
}

// SetAudio 安装已解码分析好的音频；传 nil 等价 applyAudio(null)。
func (e *Engine) SetAudio(loaded *LoadedAudio) {
	e.mu.Lock()
	if loaded == nil || loaded.Decoded == nil || loaded.Decoded.Frames == 0 {
		e.loaded = nil
		e.duration = 0
	} else {
		e.loaded = loaded
		e.duration = loaded.DurationMS
	}
	fn := e.onAudio
	e.mu.Unlock()
	if fn != nil {
		fn(loaded)
	}
}

// SetNotes 更新当前难度谱面（供之后的排程使用；已排程的事件保持到下次 startScheduler）。
func (e *Engine) SetNotes(notes []chart.MNote) {
	e.mu.Lock()
	e.notes = append(e.notes[:0:0], notes...)
	e.mu.Unlock()
}

// SetVolumes 设置音乐 / 打击音音量（0–1），增益按 0.01s 时间常数平滑过渡。
func (e *Engine) SetVolumes(music, hit float64) {
	e.mu.Lock()
	e.musicVol = clamp01(music)
	e.hitVol = clamp01(hit)
	e.mu.Unlock()
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// PlayEffect 把一段已按设备采样率预混好的单声道 PCM 加入一次性游戏音效队列。
// 不依赖 BGM/打击音调度器：暂停界面点按钮或演示无 BGM 时也能播；gain<=0 忽略。
// 数据会被复制进队列，调用方可以复用缓冲。返回是否入队。
func (e *Engine) PlayEffect(samples []float32, gain float64) bool {
	if e == nil || len(samples) == 0 || gain <= 0 || math.IsNaN(gain) {
		return false
	}
	if gain > 4 {
		gain = 4
	}
	cp := make([]float32, len(samples))
	for i, s := range samples {
		cp[i] = s * float32(gain)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.devRate <= 0 {
		return false
	}
	start := e.renderFrame + int64(math.Round(0.008*float64(e.devRate)))
	e.seClicks = append(e.seClicks, activeClick{samples: cp, startFrame: start})
	return true
}

// SetEffectVolume 设置游戏音效音量（0–1）。
func (e *Engine) SetEffectVolume(v float64) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.seGain = clamp01(v)
	e.mu.Unlock()
}

// SetDelay 设置谱面延迟（取整毫秒，不设范围限制）；播放中会 160ms 防抖后 resync。
func (e *Engine) SetDelay(ms int) {
	e.mu.Lock()
	e.delayMs = ms
	if e.playing {
		e.scheduleResyncLocked(160 * time.Millisecond)
	}
	e.mu.Unlock()
}

// SetLead 设置谱面 offset：谱面时间 0 对应的音频毫秒数（默认 ClientLeadMS = 1500）。
// 只影响 BGM 起播位置（audioPos = 谱面时间 + lead + delay）；播放中会 160ms 防抖后 resync。
func (e *Engine) SetLead(ms float64) {
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		ms = ClientLeadMS
	}
	e.mu.Lock()
	e.leadMs = ms
	if e.playing {
		e.scheduleResyncLocked(160 * time.Millisecond)
	}
	e.mu.Unlock()
}

// SetRate 设置播放倍速（编辑器 0.1~1.0，步进 0.1）；播放中会 60ms 防抖后 resync。
func (e *Engine) SetRate(rate float64) {
	e.mu.Lock()
	e.rate = rate
	if e.playing {
		e.scheduleResyncLocked(60 * time.Millisecond)
	}
	e.mu.Unlock()
}

// SetHitSound 直接设置 1P/2P 打击音开关（最多一侧开），等价 useEffect([hitSound])。
func (e *Engine) SetHitSound(state chart.SideSound) {
	e.mu.Lock()
	e.hitSound = chart.SideSound{Red: state.Red && !state.Blue, Blue: state.Blue && !state.Red}
	anyOn := e.hitSound.Red || e.hitSound.Blue
	if !anyOn {
		e.stopSchedulerLocked()
	} else if e.playing {
		start := e.renderFrame + int64(math.Round(0.02*float64(e.devRate)))
		e.startSchedulerLocked(e.smPos, start)
	}
	e.mu.Unlock()
}

// ToggleHitSound 点一侧的静音按钮（等价 toggleSideSound + useEffect）。
func (e *Engine) ToggleHitSound(side chart.Side) {
	e.mu.Lock()
	state := chart.ToggleSideSound(e.hitSound, side)
	e.mu.Unlock()
	e.SetHitSound(state)
}

func (e *Engine) hitSoundEnabledLocked() chart.Side {
	if e.hitSound.Red {
		return chart.SideRed
	}
	if e.hitSound.Blue {
		return chart.SideBlue
	}
	return ""
}
