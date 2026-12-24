package audio

import (
	"math"
	"os"
	"strings"
	"testing"
)

// TestGameAudioIssueNonGame 非 M4A 音频（Ogg/WAV/MP3 等）按文档都应报告不符合游戏要求。
func TestGameAudioIssueNonGame(t *testing.T) {
	ogg, err := os.ReadFile("testdata/tone_vorbis.ogg")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if s := GameAudioIssue(ogg); !strings.Contains(s, "Ogg") {
		t.Fatalf("ogg issue=%q want mention Ogg", s)
	}
	wav := []byte("RIFF\x24\x00\x00\x00WAVEfmt ")
	if s := GameAudioIssue(wav); !strings.Contains(s, "WAV") {
		t.Fatalf("wav issue=%q want mention WAV", s)
	}
	if s := GameAudioIssue([]byte("ID3\x03\x00\x00\x00\x00\x00\x00mp3data")); s == "" {
		t.Fatalf("mp3 should be rejected")
	}
	// 主 brand 不是 mp42 的 M4A 也要报告
	fake := []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00M4A mp42isom")
	if s := GameAudioIssue(fake); !strings.Contains(s, "mp42") {
		t.Fatalf("non-mp42 m4a issue=%q want mp42", s)
	}
}

// TestEncodeGameM4AFromOgg 把 Ogg Vorbis 解码后转成游戏要求的 M4A（AAC-LC 44.1kHz 立体声 mp42，无 edts）。
func TestEncodeGameM4AFromOgg(t *testing.T) {
	ogg, err := os.ReadFile("testdata/tone_vorbis.ogg")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dec, err := DecodeAudio(ogg)
	if err != nil {
		t.Fatalf("decode ogg: %v", err)
	}
	out, err := EncodeGameM4A(dec)
	if err != nil {
		t.Fatalf("EncodeGameM4A: %v", err)
	}
	if s := GameAudioIssue(out); s != "" {
		t.Fatalf("encoded m4a not game-compatible: %q", s)
	}
	if string(out[4:8]) != "ftyp" || string(out[8:12]) != "mp42" {
		t.Fatalf("ftyp header wrong: % x", out[:16])
	}
	back, err := DecodeAudio(out)
	if err != nil {
		t.Fatalf("decode encoded m4a: %v", err)
	}
	if back.SampleRate != 44100 || len(back.Channels) != 2 {
		t.Fatalf("encoded params rate=%d ch=%d", back.SampleRate, len(back.Channels))
	}
	if d := back.Duration(); d < 0.45 || d > 0.65 {
		t.Fatalf("encoded duration=%.3fs want ~0.5s", d)
	}
	var sum float64
	for _, v := range back.Channels[0] {
		sum += float64(v) * float64(v)
	}
	if rms := math.Sqrt(sum / float64(back.Frames)); rms < 0.02 {
		t.Fatalf("encoded output near-silent rms=%.5f", rms)
	}
}

// TestEncodeGameM4ABitrateTripled 验证游戏 M4A 编码目标码率已从 128kbps 提升到 3 倍（384kbps），
// 编码噪声信号后的平均码率应明显高于旧码率（AAC ABR 对上界有缓冲模型限制）。
func TestEncodeGameM4ABitrateTripled(t *testing.T) {
	if GameBitrate != 384000 {
		t.Fatalf("GameBitrate=%d want 384000 (3x 128kbps)", GameBitrate)
	}
	const sr = 44100
	n := sr // 1 秒立体声伪随机噪声，频谱丰富能逼近 ABR 目标
	l := make([]float32, n)
	r := make([]float32, n)
	var seed uint32 = 123456789
	next := func() float32 {
		seed = seed*1664525 + 1013904223
		return (float32(seed>>8)/float32(1<<23) - 1) * 0.35
	}
	for i := 0; i < n; i++ {
		l[i] = next()
		r[i] = next()
	}
	out, err := EncodeGameM4A(&DecodedAudio{SampleRate: sr, Channels: [][]float32{l, r}, Frames: n})
	if err != nil {
		t.Fatalf("EncodeGameM4A: %v", err)
	}
	if s := GameAudioIssue(out); s != "" {
		t.Fatalf("encoded m4a not game-compatible: %q", s)
	}
	kbps := float64(len(out)*8) / 1000.0
	if kbps < 250 {
		t.Fatalf("average bitrate=%.1fkbps too low; expected near 384kbps (3x 128kbps)", kbps)
	}
}

// TestEncodeGameM4AMono48k 单声道 48kHz 输入：重采样 + 复制到立体声后仍生成合规 M4A。
func TestEncodeGameM4AMono48k(t *testing.T) {
	const sr = 48000
	n := sr / 4 // 0.25s
	ch := make([]float32, n)
	for i := range ch {
		ch[i] = float32(0.25 * math.Sin(2*math.Pi*330*float64(i)/sr))
	}
	out, err := EncodeGameM4A(&DecodedAudio{SampleRate: sr, Channels: [][]float32{ch}, Frames: n})
	if err != nil {
		t.Fatalf("EncodeGameM4A: %v", err)
	}
	if s := GameAudioIssue(out); s != "" {
		t.Fatalf("encoded m4a not game-compatible: %q", s)
	}
	back, err := DecodeAudio(out)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if back.SampleRate != 44100 || len(back.Channels) != 2 {
		t.Fatalf("params rate=%d ch=%d", back.SampleRate, len(back.Channels))
	}
	if d := back.Duration(); d < 0.2 || d > 0.33 {
		t.Fatalf("duration=%.3fs want ~0.25s", d)
	}
}
