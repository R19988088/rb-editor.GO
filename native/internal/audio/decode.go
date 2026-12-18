// Package audio 实现音频解码（M4A/AAC-LC、MP3、FLAC、Ogg Vorbis、WAV）、WASAPI 输出、混音、打击音排程、波形包络与三频段频谱。
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/jfreymuth/oggvorbis"
	"github.com/tphakala/go-m4a/aacm4a"
)

// DecodedAudio 是解码后的 PCM，按声道存储 float32（范围约 -1..1），等价 WebAudio 的 AudioBuffer。
type DecodedAudio struct {
	SampleRate int
	Channels   [][]float32 // Channels[c][frame]
	Frames     int
}

// Duration 返回秒数（等价 buf.duration）。
func (d *DecodedAudio) Duration() float64 {
	if d == nil || d.SampleRate <= 0 || d.Frames <= 0 {
		return 0
	}
	return float64(d.Frames) / float64(d.SampleRate)
}

// DecodeAudio 把音频字节解码成 PCM。真实谱包（.rb）里的 bgm 全是 M4A（AAC-LC）；
// 另支持 MP3、FLAC、Ogg Vorbis（纯 Go 解码）与 WAV（PCM 8/16/24/32 与 float32/64），
// 覆盖上游 WebAudio decodeAudioData 的常用来源。
func DecodeAudio(data []byte) (*DecodedAudio, error) {
	if len(data) < 12 {
		return nil, errors.New("audio: 数据过短")
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return decodeM4A(data)
	}
	if string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return decodeWAV(data)
	}
	if string(data[0:4]) == "OggS" {
		return decodeOgg(data)
	}
	if string(data[0:4]) == "fLaC" {
		return decodeFLAC(data)
	}
	if isMP3Data(data) {
		return decodeMP3(data)
	}
	return nil, errors.New("audio: 不支持的音频格式（仅支持 M4A/AAC、MP3、FLAC、Ogg Vorbis 与 WAV）")
}

// isMP3Data 按魔数判断 MP3：ID3v2 标签开头，或 MPEG 音频帧同步
// （0xFF Ex/Fx 且 layer 位不为 00，用于与 ADTS AAC 的 0xFF F1/F9 区分）。
func isMP3Data(data []byte) bool {
	if len(data) >= 3 && string(data[0:3]) == "ID3" {
		return true
	}
	return len(data) >= 2 && data[0] == 0xFF && data[1]&0xE0 == 0xE0 && data[1]&0x06 != 0
}

// isOggOpus 判断 Ogg 容器里是否是 Opus 流（首包以 OpusHead 开头）。
func isOggOpus(data []byte) bool {
	n := len(data)
	if n > 512 {
		n = 512
	}
	return bytes.Contains(data[:n], []byte("OpusHead"))
}

// decodeOgg 解码 Ogg Vorbis（github.com/jfreymuth/oggvorbis，纯 Go 实现）；
// Ogg Opus / 其它 Ogg 编码给出明确提示。
func decodeOgg(data []byte) (*DecodedAudio, error) {
	if isOggOpus(data) {
		return nil, errors.New("audio: Ogg Opus 暂不支持，请改用 MP3 / FLAC / Ogg Vorbis / M4A / WAV")
	}
	samples, format, err := oggvorbis.ReadAll(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: 解码 Ogg Vorbis 失败: %w", err)
	}
	if format == nil || format.SampleRate <= 0 || format.Channels <= 0 {
		return nil, errors.New("audio: Ogg 参数无效")
	}
	ch := format.Channels
	frames := len(samples) / ch
	if frames <= 0 {
		return nil, errors.New("audio: Ogg 没有音频帧")
	}
	out := &DecodedAudio{SampleRate: format.SampleRate, Frames: frames, Channels: make([][]float32, ch)}
	for c := 0; c < ch; c++ {
		out.Channels[c] = make([]float32, frames)
	}
	for f := 0; f < frames; f++ {
		base := f * ch
		for c := 0; c < ch; c++ {
			out.Channels[c][f] = samples[base+c]
		}
	}
	return out, nil
}

func decodeM4A(data []byte) (*DecodedAudio, error) {
	data = NormalizeAACElementTags(data)
	dec, info, err := aacm4a.NewSeekableDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: 打开 M4A 失败: %w", err)
	}
	if info.SampleRate <= 0 || info.Channels <= 0 {
		return nil, fmt.Errorf("audio: M4A 参数无效 rate=%d ch=%d", info.SampleRate, info.Channels)
	}
	est := int(info.Duration.Seconds()*float64(info.SampleRate)) + 1024
	if est < 1024 {
		est = 1024
	}
	out := &DecodedAudio{
		SampleRate: info.SampleRate,
		Channels:   make([][]float32, info.Channels),
	}
	for c := range out.Channels {
		out.Channels[c] = make([]float32, 0, est)
	}
	tmp := make([]byte, 1<<16)
	frameBytes := info.Channels * 2
	carry := make([]byte, 0, frameBytes)
	for {
		n, rerr := dec.Read(tmp)
		if n > 0 {
			chunk := tmp[:n]
			if len(carry) > 0 {
				chunk = append(carry, chunk...)
				carry = carry[:0]
			}
			full := len(chunk) / frameBytes * frameBytes
			for i := 0; i < full; i += frameBytes {
				for c := 0; c < info.Channels; c++ {
					s := int16(binary.LittleEndian.Uint16(chunk[i+c*2:]))
					out.Channels[c] = append(out.Channels[c], float32(float64(s)/32768.0))
				}
			}
			if full < len(chunk) {
				carry = append(carry, chunk[full:]...)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, fmt.Errorf("audio: 解码 M4A 失败: %w", rerr)
		}
	}
	if len(out.Channels[0]) == 0 {
		return nil, errors.New("audio: M4A 没有音频帧")
	}
	out.Frames = len(out.Channels[0])
	return out, nil
}

// decodeWAV 解析 RIFF/WAVE，支持 PCM（8/16/24/32 位）与 IEEE float（32/64 位）。
func decodeWAV(data []byte) (*DecodedAudio, error) {
	pos := 12
	var (
		fmtTag          uint16
		channels        int
		sampleRate      int
		bits            int
		blockAlign      int
		pcm             []byte
		hasFmt, hasData bool
	)
	for pos+8 <= len(data) {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		body := pos + 8
		end := body + size
		if size < 0 || end > len(data) {
			end = len(data)
		}
		switch id {
		case "fmt ":
			if end-body >= 16 {
				fmtTag = binary.LittleEndian.Uint16(data[body:])
				channels = int(binary.LittleEndian.Uint16(data[body+2:]))
				sampleRate = int(binary.LittleEndian.Uint32(data[body+4:]))
				blockAlign = int(binary.LittleEndian.Uint16(data[body+12:]))
				bits = int(binary.LittleEndian.Uint16(data[body+14:]))
				if fmtTag == 0xFFFE && end-body >= 40 {
					// WAVE_FORMAT_EXTENSIBLE：SubFormat GUID 的前 2 字节即实际格式标签
					fmtTag = binary.LittleEndian.Uint16(data[body+24:])
				}
				hasFmt = true
			}
		case "data":
			pcm = data[body:end]
			hasData = true
		}
		pos = end + size&1
	}
	if !hasFmt || !hasData {
		return nil, errors.New("audio: WAV 缺少 fmt/data 块")
	}
	if channels <= 0 || sampleRate <= 0 || bits <= 0 {
		return nil, errors.New("audio: WAV 参数无效")
	}
	bytesPer := bits / 8
	if bytesPer <= 0 {
		return nil, errors.New("audio: WAV 位深无效")
	}
	if blockAlign < channels*bytesPer {
		blockAlign = channels * bytesPer
	}
	frames := len(pcm) / blockAlign
	if frames <= 0 {
		return nil, errors.New("audio: WAV 没有采样")
	}
	out := &DecodedAudio{SampleRate: sampleRate, Frames: frames, Channels: make([][]float32, channels)}
	for c := range out.Channels {
		out.Channels[c] = make([]float32, frames)
	}
	for f := 0; f < frames; f++ {
		base := f * blockAlign
		for c := 0; c < channels; c++ {
			off := base + c*bytesPer
			var v float64
			switch {
			case fmtTag == 3 && bits == 32:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[off:])))
			case fmtTag == 3 && bits == 64:
				v = math.Float64frombits(binary.LittleEndian.Uint64(pcm[off:]))
			case fmtTag == 1 && bits == 8:
				v = (float64(pcm[off]) - 128) / 128
			case fmtTag == 1 && bits == 16:
				v = float64(int16(binary.LittleEndian.Uint16(pcm[off:]))) / 32768
			case fmtTag == 1 && bits == 24:
				b := int32(pcm[off]) | int32(pcm[off+1])<<8 | int32(pcm[off+2])<<16
				if b&0x800000 != 0 {
					b |= ^0xFFFFFF
				}
				v = float64(b) / 8388608
			case fmtTag == 1 && bits == 32:
				v = float64(int32(binary.LittleEndian.Uint32(pcm[off:]))) / 2147483648
			default:
				return nil, fmt.Errorf("audio: 不支持的 WAV 编码 tag=%d bits=%d", fmtTag, bits)
			}
			out.Channels[c][f] = float32(v)
		}
	}
	return out, nil
}
