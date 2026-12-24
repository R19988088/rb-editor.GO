package audio

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

func makeDecoded(devRate int, seconds float64, ramp bool) *DecodedAudio {
	frames := int(float64(devRate) * seconds)
	dec := &DecodedAudio{SampleRate: devRate, Frames: frames, Channels: make([][]float32, 2)}
	dec.Channels[0] = make([]float32, frames)
	dec.Channels[1] = make([]float32, frames)
	for i := 0; i < frames; i++ {
		if ramp {
			v := float32(i) / 1e6
			dec.Channels[0][i] = v
			dec.Channels[1][i] = v
		} else {
			dec.Channels[0][i] = 0.5
			dec.Channels[1][i] = 0.5
		}
	}
	return dec
}

func encodeWAV16(sr, ch int, data [][]float32) []byte {
	frames := len(data[0])
	blockAlign := ch * 2
	pcmLen := frames * blockAlign
	buf := make([]byte, 44+pcmLen)
	copy(buf[0:], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+pcmLen))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], uint16(ch))
	binary.LittleEndian.PutUint32(buf[24:], uint32(sr))
	binary.LittleEndian.PutUint32(buf[28:], uint32(sr*blockAlign))
	binary.LittleEndian.PutUint16(buf[32:], uint16(blockAlign))
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(pcmLen))
	off := 44
	for f := 0; f < frames; f++ {
		for c := 0; c < ch; c++ {
			v := data[c][f]
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			binary.LittleEndian.PutUint16(buf[off:], uint16(int16(math.Round(float64(v)*32767))))
			off += 2
		}
	}
	return buf
}

func TestDecodeWAVPCM16(t *testing.T) {
	ch0 := []float32{0, 0.5, -0.5, 1}
	ch1 := []float32{0.25, -0.25, 0, 0.75}
	wav := encodeWAV16(44100, 2, [][]float32{ch0, ch1})
	dec, err := DecodeAudio(wav)
	if err != nil {
		t.Fatalf("DecodeAudio: %v", err)
	}
	if dec.SampleRate != 44100 || len(dec.Channels) != 2 || dec.Frames != 4 {
		t.Fatalf("参数错误: %+v", dec)
	}
	for f := 0; f < 4; f++ {
		if math.Abs(float64(dec.Channels[0][f]-ch0[f])) > 1e-4 {
			t.Errorf("ch0[%d] got %v want %v", f, dec.Channels[0][f], ch0[f])
		}
		if math.Abs(float64(dec.Channels[1][f]-ch1[f])) > 1e-4 {
			t.Errorf("ch1[%d] got %v want %v", f, dec.Channels[1][f], ch1[f])
		}
	}
	if _, err := DecodeAudio([]byte("not audio data")); err == nil {
		t.Error("非法数据应当报错")
	}
}

func TestDecodeRealM4AFromRbPackage(t *testing.T) {
	const samplePath = `E:\下载\动感弹珠 rb 谱面\RBHOT AC colette PACK\532nm.rb`
	if _, err := os.Stat(samplePath); err != nil {
		t.Skipf("真实谱包不存在，跳过: %v", err)
	}
	raw, err := os.ReadFile(samplePath)
	if err != nil {
		t.Skipf("读取谱包失败: %v", err)
	}
	pkg, err := rb.LoadRbPackage(raw)
	if err != nil {
		t.Fatalf("LoadRbPackage: %v", err)
	}
	loaded, err := PrepareAudio(pkg.Bgm)
	if err != nil {
		t.Fatalf("PrepareAudio: %v", err)
	}
	dec := loaded.Decoded
	if dec.SampleRate != 44100 || len(dec.Channels) != 2 {
		t.Fatalf("格式 got sr=%d ch=%d", dec.SampleRate, len(dec.Channels))
	}
	if dec.Frames < 4314000 || dec.Frames > 4315000 {
		t.Fatalf("帧数 got %d", dec.Frames)
	}
	wantDur := dec.Duration()*1000 - ClientLeadMS
	if math.Abs(loaded.DurationMS-wantDur) > 1e-6 {
		t.Fatalf("duration got %v want %v", loaded.DurationMS, wantDur)
	}
	if loaded.Waveform == nil || len(loaded.Waveform.Data) == 0 {
		t.Fatal("波形为空")
	}
	if loaded.Spectrum == nil || loaded.Spectrum.Frames == 0 {
		t.Fatal("频谱为空")
	}
	// 波形桶数：clamp(round(97.825*100), 2048, 16384) = 9783 桶
	if got, want := len(loaded.Waveform.Data)/2, 9783; got != want {
		t.Fatalf("波形桶数 got %d want %d", got, want)
	}
	t.Logf("M4A decoded: %d frames %.3fs, waveform buckets=%d, spectrum frames=%d ref=%.4f",
		dec.Frames, dec.Duration(), len(loaded.Waveform.Data)/2, loaded.Spectrum.Frames, loaded.Spectrum.Reference)
}

func TestClickBuffer(t *testing.T) {
	own := ClickBuffer(chart.SoundOwn, 48000)
	if len(own) != 1680 { // floor(48000*0.035)
		t.Fatalf("len got %d want 1680", len(own))
	}
	for _, i := range []int{0, 1, 10, 500, 1679} {
		want := math.Sin((2*math.Pi*1200*float64(i))/48000) * math.Exp(-float64(i)/(1680*0.22))
		if math.Abs(float64(own[i])-want) > 1e-6 {
			t.Errorf("own[%d] got %v want %v", i, own[i], want)
		}
	}
	if own[0] != 0 {
		t.Errorf("own[0] got %v want 0", own[0])
	}
	sup := ClickBuffer(chart.SoundSupplement, 44100)
	if len(sup) != 1543 {
		t.Fatalf("44100 len got %d want 1543", len(sup))
	}
	want := math.Sin((2*math.Pi*900*float64(7))/44100) * math.Exp(-float64(7)/(1543*0.22))
	if math.Abs(float64(sup[7])-want) > 1e-6 {
		t.Errorf("sup[7] got %v want %v", sup[7], want)
	}
}

type fakeClock struct{ ns int64 }

func newTestEngine(devRate int) (*Engine, *fakeClock) {
	e := newEngineCore(devRate)
	c := &fakeClock{}
	e.nowFn = func() int64 { return c.ns }
	return e, c
}

func (e *Engine) testRender(frames int) []float32 {
	out := make([]float32, frames*2)
	e.mu.Lock()
	e.mixLocked(out, frames)
	e.mu.Unlock()
	return out
}

func TestTransportBasicsAndSmoothClock(t *testing.T) {
	e, clk := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	loaded := PrepareDecoded(dec)
	if loaded.DurationMS != 2500 {
		t.Fatalf("DurationMS got %v want 2500", loaded.DurationMS)
	}
	e.SetAudio(loaded)
	e.SetHitSound(chart.SideSound{})

	e.Seek(300)
	if st := e.State(); st.OffsetRef != 300 || st.NowMS != 300 || st.Playing {
		t.Fatalf("Seek 状态错误: %+v", st)
	}
	e.Play()
	st := e.State()
	if !st.Playing || st.PlayStart != 300 || st.OffsetRef != 300 {
		t.Fatalf("Play 状态错误: %+v", st)
	}
	// 20ms 起播延迟：前 960 帧静音
	head := e.testRender(960)
	for i, v := range head {
		if v != 0 {
			t.Fatalf("起播前 head[%d]=%v 应为 0", i, v)
		}
	}
	body := e.testRender(2)
	want0 := dec.Channels[0][86400] // (300+1500)ms → 1.8s*48000
	if math.Abs(float64(body[0]-want0)) > 1e-5 {
		t.Fatalf("BGM 起点 got %v want %v", body[0], want0)
	}
	if math.Abs(float64(body[2]-dec.Channels[0][86401])) > 1e-5 {
		t.Fatalf("BGM 第二帧 got %v want %v", body[2], dec.Channels[0][86401])
	}
	// 继续渲染到总共 0.5s（24000 帧）
	e.testRender(24000 - 962)
	// 平滑时钟：600ms 后 pos=900，dspPos=780，drift=-120（不触发直接对齐）→ 调 25% 到 870
	clk.ns = 600 * int64(time.Millisecond)
	got := e.NowMS()
	if math.Abs(got-870) > 0.01 {
		t.Fatalf("NowMS got %v want 870", got)
	}
	e.Pause()
	st = e.State()
	if st.Playing || st.OffsetRef != 300 || st.NowMS != 300 {
		t.Fatalf("Pause 应回到 playStart=300: %+v", st)
	}
	// 暂停后混音全为 0
	after := e.testRender(480)
	for i, v := range after {
		if v != 0 {
			t.Fatalf("暂停后仍有输出 after[%d]=%v", i, v)
		}
	}
}

func TestBgmEndStopsPlaying(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	e.Seek(2400) // 起点 (2400+1500)=3.9s，剩 0.1s = 4800 帧
	e.Play()
	e.testRender(960 + 4790)
	if !e.State().Playing {
		t.Fatal("BGM 尚未结束不应停止")
	}
	e.testRender(10)
	if e.State().Playing {
		t.Fatal("BGM 播完后 playing 应为 false")
	}
}

func TestSchedulerMixAndPause(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	dec.Channels[0] = make([]float32, dec.Frames) // 全部静音，便于只观察打击音
	dec.Channels[1] = make([]float32, dec.Frames)
	e.SetAudio(PrepareDecoded(dec))
	notes := []chart.MNote{
		{ID: "r0", Side: chart.SideRed, Time: 0, Kind: chart.KindNote},
		{ID: "b50", Side: chart.SideBlue, Time: 50, Kind: chart.KindNote},
		{ID: "r100", Side: chart.SideRed, Time: 100, Kind: chart.KindNote},
		{ID: "b100", Side: chart.SideBlue, Time: 100, Kind: chart.KindNote},
	}
	e.SetNotes(notes)
	e.SetHitSound(chart.SideSound{Red: true})
	e.Play()

	out := e.testRender(7000) // 覆盖到 100ms 事件之后
	own := e.clickOwn
	sup := e.clickSupp
	const start = 960
	checkFrame := func(frame int, want float32, name string) {
		got := out[frame*2]
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("%s frame %d: got %v want %v", name, frame, got, want)
		}
		if out[frame*2+1] != got {
			t.Errorf("%s frame %d: L/R 应相同 (%v vs %v)", name, frame, got, out[frame*2+1])
		}
	}
	// 0ms own
	checkFrame(start, own[0], "own0")
	checkFrame(start+1, own[1], "own0+1")
	// 50ms supplement（帧 start+2400）
	checkFrame(start+2400, sup[0], "sup50")
	checkFrame(start+2400+1, sup[1], "sup50+1")
	// 100ms 双押 → 仍为 own（只响一次）
	checkFrame(start+4800, own[0], "own100")
	checkFrame(start+4800+1, own[1], "own100+1")

	// 暂停后新块静音
	e.Pause()
	silent := e.testRender(480)
	for i, v := range silent {
		if v != 0 {
			t.Fatalf("Pause 后混音不为 0: [%d]=%v", i, v)
		}
	}
}

func TestSilentGapBetweenClicks(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	dec.Channels[0] = make([]float32, dec.Frames)
	dec.Channels[1] = make([]float32, dec.Frames)
	e.SetAudio(PrepareDecoded(dec))
	e.SetNotes([]chart.MNote{
		{ID: "a", Side: chart.SideRed, Time: 0, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideRed, Time: 100, Kind: chart.KindNote},
	})
	e.SetHitSound(chart.SideSound{Red: true})
	e.Play()
	out := e.testRender(960 + 4800)
	// 第一颗 click 1680 帧后结束（960+1680=2640），到第二颗起点（5760）之间应有长静音段
	for f := 960 + 1680; f < 960+4750; f++ {
		if out[f*2] != 0 {
			t.Fatalf("静音段 frame %d 有值 %v", f, out[f*2])
		}
	}
}

func TestRateResyncAndDelay(t *testing.T) {
	e, clk := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	e.Seek(300)
	e.Play()
	e.testRender(1000)
	e.SetRate(0.5)
	e.Resync() // 跳过 60ms 防抖，直接验证 resync 语义
	// resync 后 bgmStartFrame = 1000 + 960 = 1960，source 从 86400 开始，每输出帧 0.5 采样
	e.testRender(960)
	fr := e.testRender(4)
	src := dec.Channels[0]
	wantA := float64(src[86400]) // 整数位置
	wantB := (float64(src[86400]) + float64(src[86401])) * 0.5
	if math.Abs(float64(fr[0])-wantA) > 1e-5 {
		t.Errorf("0.5x frame0 got %v want %v", fr[0], wantA)
	}
	if math.Abs(float64(fr[2])-wantB) > 1e-5 {
		t.Errorf("0.5x frame1 got %v want %v", fr[2], wantB)
	}
	// 平滑时钟按新倍速 0.5 推进：100ms → +50ms
	clk.ns = 100 * int64(time.Millisecond)
	if got := e.NowMS(); math.Abs(got-350) > 0.01 {
		t.Errorf("0.5x NowMS got %v want 350", got)
	}

	// 延迟：正值让 BGM 起点后移
	e.StopPlayback()
	e.SetDelay(200)
	e.Seek(300)
	e.Play()
	e.testRender(960)
	fr = e.testRender(1)
	wantDelay := src[96000] // (300+1500+200)ms = 2.0s → 96000
	if math.Abs(float64(fr[0]-wantDelay)) > 1e-5 {
		t.Errorf("delay 起点 got %v want %v", fr[0], wantDelay)
	}
	// 延迟不限制 ±5000ms：大延迟/大负延迟原样记录
	e.StopPlayback()
	e.SetDelay(99999)
	if got := e.State().DelayMS; got != 99999 {
		t.Errorf("SetDelay 大正值 got %v want 99999", got)
	}
	e.SetDelay(-99999)
	if got := e.State().DelayMS; got != -99999 {
		t.Errorf("SetDelay 大负值 got %v want -99999", got)
	}
}

func TestNudgeAndScroll(t *testing.T) {
	e, clk := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	e.Seek(100)
	e.Play()
	e.Nudge(50)
	st := e.State()
	if st.NowMS != 150 || st.OffsetRef != 150 || st.PlayStart != 150 {
		t.Fatalf("Nudge 状态错误: %+v", st)
	}
	// Nudge 会重置平滑时钟锚点
	clk.ns = 100 * int64(time.Millisecond)
	if got := e.NowMS(); math.Abs(got-250) > 0.01 {
		t.Fatalf("Nudge 后 NowMS got %v want 250", got)
	}
	// Nudge 撞到上限 duration=2500
	e.Nudge(10000)
	if st := e.State(); st.NowMS != 2500 {
		t.Fatalf("Nudge 上限 got %v want 2500", st.NowMS)
	}
	// 播放中 ScrollTo 改 offsetRef / playStart / 平滑时钟
	e.ScrollTo(600)
	st = e.State()
	if st.OffsetRef != 600 || st.PlayStart != 600 || st.NowMS != 600 {
		t.Fatalf("ScrollTo 状态错误: %+v", st)
	}
	e.Resync()
	body := e.testRender(960 + 2)
	want := dec.Channels[0][100800] // (600+1500)ms = 2.1s → 100800
	if math.Abs(float64(body[960*2]-want)) > 1e-5 {
		t.Fatalf("ScrollTo+Resync 后 BGM got %v want %v", body[960*2], want)
	}
}

func TestSetLeadShiftsBgmStart(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	// 谱面 offset 改成 500ms：谱面时间 0 对应音频 0.5s
	e.SetLead(500)
	if st := e.State(); st.LeadMS != 500 {
		t.Fatalf("LeadMS got %v want 500", st.LeadMS)
	}
	e.Seek(0)
	e.Play()
	e.testRender(960)
	fr := e.testRender(1)
	want := dec.Channels[0][24000] // (0+500)ms = 0.5s → 24000
	if math.Abs(float64(fr[0]-want)) > 1e-5 {
		t.Fatalf("lead 起点 got %v want %v", fr[0], want)
	}
	// 播放中改 lead：Resync 后 BGM 按新 lead 起播
	e.SetLead(1000)
	e.Resync()
	body := e.testRender(960 + 1)
	y := dec.Channels[0][48000] // (0+1000)ms = 1.0s → 48000
	if math.Abs(float64(body[960*2]-y)) > 1e-5 {
		t.Fatalf("resync 后 lead 起点 got %v want %v", body[960*2], y)
	}
	// 按需求不设上下限：负值与大值原样保留，NaN 兜底回默认提前量。
	e.SetLead(-50)
	if got := e.State().LeadMS; got != -50 {
		t.Fatalf("SetLead(-50) got %v want -50", got)
	}
	e.SetLead(999999)
	if got := e.State().LeadMS; got != 999999 {
		t.Fatalf("SetLead(999999) got %v want 999999", got)
	}
	e.SetLead(math.NaN())
	if got := e.State().LeadMS; got != ClientLeadMS {
		t.Fatalf("SetLead(NaN) got %v want %v", got, ClientLeadMS)
	}
}

func TestLeadPlusDelayShiftsBgmStart(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	// 有效音频偏移 = 谱面 offset（Lead） + 偏移补偿（Delay）：978 + 50 = 1028ms。
	e.SetLead(978)
	e.SetDelay(50)
	e.Seek(0)
	e.Play()
	e.testRender(960)
	fr := e.testRender(1)
	want := dec.Channels[0][49344] // 1028ms × 48kHz = 49344
	if math.Abs(float64(fr[0]-want)) > 1e-5 {
		t.Fatalf("lead+delay 起点 got %v want %v", fr[0], want)
	}
}

func TestGainSmoothing(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false) // 常量 0.5
	e.SetAudio(PrepareDecoded(dec))
	e.SetHitSound(chart.SideSound{})
	e.Play()
	e.SetVolumes(0, 1)
	// 播放起点在 960 帧之后；先渲染到 960 帧（静音路径下增益也按 exp 衰减）
	e.testRender(960)
	// 由于 SetVolumes 在静音块也做了平滑：960 帧 = 20ms = 2τ → gain = exp(-2) ≈ 0.1353
	fr := e.testRender(1)
	want := 0.5 * math.Exp(-2.0)
	if math.Abs(float64(fr[0])-want) > 2e-3 {
		t.Fatalf("增益平滑 frame got %v want ≈%v", fr[0], want)
	}
}

func TestToggleHitSoundSemantics(t *testing.T) {
	e, _ := newTestEngine(48000)
	dec := makeDecoded(48000, 4.0, false)
	dec.Channels[0] = make([]float32, dec.Frames)
	dec.Channels[1] = make([]float32, dec.Frames)
	e.SetAudio(PrepareDecoded(dec))
	e.SetNotes([]chart.MNote{{ID: "a", Side: chart.SideRed, Time: 100, Kind: chart.KindNote}})
	// 默认 {red:true, blue:false}
	e.ToggleHitSound(chart.SideRed) // → 全关
	if hs := e.State().HitSound; hs.Red || hs.Blue {
		t.Fatalf("toggle red 应全关: %+v", hs)
	}
	e.ToggleHitSound(chart.SideBlue) // → blue
	if hs := e.State().HitSound; hs.Red || !hs.Blue {
		t.Fatalf("toggle blue 应仅开 blue: %+v", hs)
	}
	e.ToggleHitSound(chart.SideRed) // → red（另一侧自动关）
	if hs := e.State().HitSound; !hs.Red || hs.Blue {
		t.Fatalf("toggle red 应仅开 red: %+v", hs)
	}
	// SetHitSound 传双侧同开时应只保留一侧（与 toggle 后状态约束一致）
	e.SetHitSound(chart.SideSound{Red: true, Blue: true})
	if hs := e.State().HitSound; hs.Red || hs.Blue {
		t.Fatalf("双侧同开不应同时生效: %+v", hs)
	}
}

func TestWASAPIDeviceSmoke(t *testing.T) {
	if os.Getenv("RB_AUDIO_DEVICE_TEST") == "" {
		t.Skip("设置 RB_AUDIO_DEVICE_TEST=1 运行真实 WASAPI 输出冒烟测试")
	}
	e := NewEngine()
	defer e.Close()
	st := e.State()
	if st.DeviceErr != nil {
		t.Fatalf("打开 WASAPI 失败: %v", st.DeviceErr)
	}
	t.Logf("device rate=%d", st.DeviceRate)
	rate := st.DeviceRate
	dec := makeDecoded(rate, 3.0, true)
	e.SetAudio(PrepareDecoded(dec))
	e.SetNotes([]chart.MNote{{ID: "a", Side: chart.SideRed, Time: 0, Kind: chart.KindNote}, {ID: "b", Side: chart.SideRed, Time: 300, Kind: chart.KindNote}})
	e.Play()
	time.Sleep(500 * time.Millisecond)
	if !e.State().Playing {
		t.Fatal("真实设备播放 500ms 后 playing 应为 true")
	}
	frames := e.RenderedFrames()
	if frames < int64(rate)/4 {
		t.Fatalf("设备渲染帧数过少: %d", frames)
	}
	now := e.NowMS()
	if now < 300 || now > 900 {
		t.Fatalf("500ms 后播放位置异常: %v", now)
	}
	e.Pause()
	if e.State().Playing {
		t.Fatal("Pause 后仍在播放")
	}
	t.Logf("WASAPI smoke ok: frames=%d now=%.1fms", frames, now)
}
