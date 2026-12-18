package audio

import (
	"math"
	"os"
	"testing"
)

func rmsOf(ch []float32) float64 {
	var sum float64
	for _, v := range ch {
		sum += float64(v) * float64(v)
	}
	if len(ch) == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(len(ch)))
}

// TestDecodeMP3 解码 ffmpeg 生成的 0.5s 440Hz 立体声 MP3（纯 Go go-mp3）。
func TestDecodeMP3(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dec, err := DecodeAudio(data)
	if err != nil {
		t.Fatalf("DecodeAudio(mp3): %v", err)
	}
	if dec.SampleRate != 44100 || len(dec.Channels) != 2 {
		t.Fatalf("mp3 params: rate=%d ch=%d", dec.SampleRate, len(dec.Channels))
	}
	// MP3 有编码器前后填充，0.5s 素材解码后约 0.52–0.65s
	if d := dec.Duration(); d < 0.45 || d > 0.75 {
		t.Fatalf("mp3 duration=%.3fs want ~0.5s", d)
	}
	if r := rmsOf(dec.Channels[0]); r < 0.02 || r > 0.3 {
		t.Fatalf("mp3 rms=%.4f want ~0.088", r)
	}
	if s := GameAudioIssue(data); s == "" || s[:2] != "MP" {
		t.Fatalf("mp3 GameAudioIssue=%q want MP3 rejected", s)
	}
}

// TestDecodeFLAC 解码 ffmpeg 生成的 0.5s 440Hz 立体声 FLAC（纯 Go mewkiz/flac）。
func TestDecodeFLAC(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.flac")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dec, err := DecodeAudio(data)
	if err != nil {
		t.Fatalf("DecodeAudio(flac): %v", err)
	}
	if dec.SampleRate != 44100 || len(dec.Channels) != 2 {
		t.Fatalf("flac params: rate=%d ch=%d", dec.SampleRate, len(dec.Channels))
	}
	if d := dec.Duration(); d < 0.45 || d > 0.55 {
		t.Fatalf("flac duration=%.3fs want 0.5s", d)
	}
	if r := rmsOf(dec.Channels[0]); r < 0.02 || r > 0.3 {
		t.Fatalf("flac rms=%.4f want ~0.088", r)
	}
	if s := GameAudioIssue(data); s == "" || s[:4] != "FLAC" {
		t.Fatalf("flac GameAudioIssue=%q want FLAC rejected", s)
	}
}

// TestCommonFormatsTranscodeToGameM4A MP3/FLAC 解码后经 EncodeGameM4A 转成游戏合规 M4A 并可回解。
func TestCommonFormatsTranscodeToGameM4A(t *testing.T) {
	for _, name := range []string{"tone.mp3", "tone.flac", "tone_vorbis.ogg"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		dec, err := DecodeAudio(data)
		if err != nil {
			t.Fatalf("%s decode: %v", name, err)
		}
		out, err := EncodeGameM4A(dec)
		if err != nil {
			t.Fatalf("%s encode: %v", name, err)
		}
		if s := GameAudioIssue(out); s != "" {
			t.Fatalf("%s -> game m4a issue: %q", name, s)
		}
		back, err := DecodeAudio(out)
		if err != nil || back.SampleRate != 44100 || len(back.Channels) != 2 {
			t.Fatalf("%s roundtrip: %v rate=%d ch=%d", name, err, back.SampleRate, len(back.Channels))
		}
		if d := back.Duration(); d < 0.45 || d > 0.8 {
			t.Fatalf("%s roundtrip duration=%.3f", name, d)
		}
	}
}
