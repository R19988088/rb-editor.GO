package audio

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"
)

// TestDecodeOggVorbis 用 ffmpeg 生成的 0.5s 440Hz 立体声 Ogg Vorbis 夹具验证纯 Go 解码。
func TestDecodeOggVorbis(t *testing.T) {
	data, err := os.ReadFile("testdata/tone_vorbis.ogg")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dec, err := DecodeAudio(data)
	if err != nil {
		t.Fatalf("DecodeAudio(ogg): %v", err)
	}
	if dec.SampleRate != 44100 {
		t.Fatalf("sample rate=%d want 44100", dec.SampleRate)
	}
	if len(dec.Channels) != 2 {
		t.Fatalf("channels=%d want 2", len(dec.Channels))
	}
	dur := dec.Duration()
	if dur < 0.45 || dur > 0.65 {
		t.Fatalf("duration=%.3fs want ~0.5s", dur)
	}
	if dec.Frames != len(dec.Channels[0]) {
		t.Fatalf("frames=%d len(ch0)=%d", dec.Frames, len(dec.Channels[0]))
	}
	var sum float64
	for _, v := range dec.Channels[0] {
		sum += float64(v) * float64(v)
	}
	rms := math.Sqrt(sum / float64(dec.Frames))
	// ffmpeg sine 默认幅度 1/8 → RMS ≈ 0.088
	if rms < 0.02 || rms > 0.3 {
		t.Fatalf("rms=%.4f want ~0.088 (non-silent sine)", rms)
	}
}

// TestDecodeOggOpusAndUnknown 确认 Ogg Opus 给出明确提示，未知容器报不支持格式。
func TestDecodeOggOpusAndUnknown(t *testing.T) {
	opus := append([]byte("OggS\x00\x02"), bytes.Repeat([]byte{0}, 20)...)
	opus = append(opus, []byte("OpusHead\x01\x02")...)
	_, err := DecodeAudio(opus)
	if err == nil || !strings.Contains(err.Error(), "Opus") {
		t.Fatalf("opus error=%v want Opus hint", err)
	}
	midi := []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x01\x01\xe0MTrk")
	if _, err := DecodeAudio(midi); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Fatalf("unknown error=%v want unsupported", err)
	}
}
