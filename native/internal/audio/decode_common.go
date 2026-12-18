package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"
)

// decodeMP3 解码 MP3（github.com/hajimehoshi/go-mp3，纯 Go）。
// go-mp3 输出 16-bit 小端立体声交错 PCM（单声道也会展开成双声道）。
func decodeMP3(data []byte) (*DecodedAudio, error) {
	d, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: 解码 MP3 失败: %w", err)
	}
	sr := d.SampleRate()
	if sr <= 0 {
		return nil, errors.New("audio: MP3 采样率无效")
	}
	raw, err := io.ReadAll(d)
	if err != nil {
		return nil, fmt.Errorf("audio: 读取 MP3 失败: %w", err)
	}
	frames := len(raw) / 4
	if frames <= 0 {
		return nil, errors.New("audio: MP3 没有音频帧")
	}
	ch0 := make([]float32, frames)
	ch1 := make([]float32, frames)
	for i := 0; i < frames; i++ {
		l := int16(binary.LittleEndian.Uint16(raw[i*4:]))
		r := int16(binary.LittleEndian.Uint16(raw[i*4+2:]))
		ch0[i] = float32(l) / 32768
		ch1[i] = float32(r) / 32768
	}
	return &DecodedAudio{SampleRate: sr, Channels: [][]float32{ch0, ch1}, Frames: frames}, nil
}

// decodeFLAC 解码 FLAC（github.com/mewkiz/flac，纯 Go），支持任意位深（8/16/24/32）与 1–8 声道。
func decodeFLAC(data []byte) (*DecodedAudio, error) {
	stream, err := flac.New(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: 解码 FLAC 失败: %w", err)
	}
	defer stream.Close()
	info := stream.Info
	if info == nil || info.SampleRate == 0 || info.NChannels == 0 {
		return nil, errors.New("audio: FLAC 参数无效")
	}
	sr := int(info.SampleRate)
	ch := int(info.NChannels)
	bits := info.BitsPerSample
	if bits == 0 {
		bits = 16
	}
	scale := float64(int64(1) << (bits - 1))
	chs := make([][]float32, ch)
	for {
		f, err := stream.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("audio: 解码 FLAC 帧失败: %w", err)
		}
		if f == nil {
			continue
		}
		n := int(f.BlockSize)
		for c := 0; c < ch && c < len(f.Subframes); c++ {
			ss := f.Subframes[c].Samples
			for i := 0; i < n && i < len(ss); i++ {
				chs[c] = append(chs[c], float32(float64(ss[i])/scale))
			}
		}
	}
	frames := len(chs[0])
	if frames <= 0 {
		return nil, errors.New("audio: FLAC 没有音频帧")
	}
	// 各声道帧数对齐（正常 FLAC 完全一致，防御性截到最短）
	for c := 1; c < ch; c++ {
		if len(chs[c]) < frames {
			frames = len(chs[c])
		}
	}
	if frames <= 0 {
		return nil, errors.New("audio: FLAC 没有音频帧")
	}
	for c := 0; c < ch; c++ {
		chs[c] = chs[c][:frames]
	}
	return &DecodedAudio{SampleRate: sr, Channels: chs, Frames: frames}, nil
}
