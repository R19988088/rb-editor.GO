package ui

import (
	"math"
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/audio"
)

// TestEmbeddedSEDecode 确认内嵌的官方 M4A 判定音/系统音全部能被现有解码器解开并重采样到 48k。
func TestEmbeddedSEDecode(t *testing.T) {
	for _, name := range demoSENames {
		data, err := assets.Read("se/" + name + ".m4a")
		if err != nil {
			t.Fatalf("%s 未内嵌: %v", name, err)
		}
		dec, err := audio.DecodeAudio(data)
		if err != nil {
			t.Fatalf("%s 解码失败: %v", name, err)
		}
		if dec.Frames == 0 || len(dec.Channels) == 0 || dec.SampleRate <= 0 {
			t.Fatalf("%s 解码为空: %+v", name, dec)
		}
		mono := dec.Channels[0]
		out := demoResampleMono(mono, dec.SampleRate, 48000)
		want := int(math.Ceil(float64(len(mono)) * 48000 / float64(dec.SampleRate)))
		if len(out) != want || len(out) == 0 {
			t.Fatalf("%s 重采样长度=%d want %d (rate=%d frames=%d)", name, len(out), want, dec.SampleRate, dec.Frames)
		}
		t.Logf("%s: rate=%d ch=%d frames=%d dur=%.3fs out48k=%d", name, dec.SampleRate, len(dec.Channels), dec.Frames, dec.Duration(), len(out))
	}
}

// TestEmbeddedVoiceDecode 确认 18 条 Classic 官方语音全部内嵌且可被现有解码器解开。
func TestEmbeddedVoiceDecode(t *testing.T) {
	for _, name := range demoVoiceNames {
		data, err := assets.Read("voice/" + name + ".m4a")
		if err != nil {
			t.Fatalf("%s 未内嵌: %v", name, err)
		}
		dec, err := audio.DecodeAudio(data)
		if err != nil || dec == nil || dec.Frames == 0 || len(dec.Channels) == 0 || dec.SampleRate <= 0 {
			t.Fatalf("%s 解码失败: %v (%+v)", name, err, dec)
		}
		t.Logf("%s: rate=%d ch=%d frames=%d dur=%.3fs", name, dec.SampleRate, len(dec.Channels), dec.Frames, dec.Duration())
	}
}

// TestDemoHitSEName 核对判定音映射：CPU 对手用 RIVAL，玩家按判定取 JUST/GREAT/GOOD，MISS 不播。
func TestDemoHitSEName(t *testing.T) {
	cases := []struct {
		ev   demoHitEv
		want string
	}{
		{demoHitEv{judge: demoJudgeJust}, "shot_just"},
		{demoHitEv{judge: demoJudgeGreat}, "shot_great"},
		{demoHitEv{judge: demoJudgeGood}, "shot_good"},
		{demoHitEv{judge: demoJudgeMiss}, ""},
		{demoHitEv{judge: demoJudgeJust, cpu: true}, "shot_rival"},
		{demoHitEv{judge: demoJudgeGreat, cpu: true}, "shot_rival"},
		{demoHitEv{judge: demoJudgeGood, cpu: true}, "shot_rival"},
		{demoHitEv{judge: demoJudgeMiss, cpu: true}, ""},
	}
	for i, c := range cases {
		if got := demoHitSEName(c.ev); got != c.want {
			t.Fatalf("case[%d] %+v → %q want %q", i, c.ev, got, c.want)
		}
	}
}

func TestDemoSEBankNilAndResample(t *testing.T) {
	var b *demoSEBank
	b.Play("shot_just", 1) // 不应 panic
	b.PlayAfter("se_clear", 0, 1)
	b.Tick()
	b.Reset()
	if b.Loaded() != 0 {
		t.Fatal("nil bank Loaded() 应为 0")
	}
	if got := demoResampleMono([]float32{1, -1}, 24000, 48000); len(got) != 4 {
		t.Fatalf("2x 上采样长度=%d want 4", len(got))
	}
	if got := demoResampleMono(nil, 48000, 48000); got != nil {
		t.Fatal("空输入应返回 nil")
	}
}
