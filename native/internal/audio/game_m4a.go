package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	goaacpcm "github.com/tphakala/go-aac/pcm"
	m4a "github.com/tphakala/go-m4a"
)

// 游戏客户端（REFLEC BEAT plus）对 bgm/pre 条目的音频格式要求，来自项目文档
// （reflect-beat-plus-rb-format/README.md §7.2、§8.4、§10 与 web-src/SPEC.md:157）：
//   - M4A（MP4 容器），ftyp 主 brand 为 mp42（官方包兼容列表 M4A / mp42 / isom / ndia）
//   - AAC-LC，44.1 kHz，立体声；文档约 128 kbps，按用户要求提升到 3 倍（384 kbps）
//   - 不能带 edit list（edts/elst）或 sgpd/sbgp，否则客户端报 Audio decoder returned an empty clip
const (
	GameSampleRate = 44100
	GameChannels   = 2
	GameBitrate    = 384000
)

// GameAudioIssue 按文档检查音频字节是否符合游戏客户端要求：
// 符合返回 ""，否则返回简短中文原因（可直接显示给用户）。
// 仅用于提示与校验，不阻止编辑器内播放 Ogg/WAV 等其他来源。
func GameAudioIssue(data []byte) string {
	if len(data) >= 12 && (string(data[0:4]) == "OggS") {
		return "Ogg 不是游戏支持的格式（bgm/pre 只支持 M4A AAC-LC）"
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return "WAV 不是游戏支持的格式（bgm/pre 只支持 M4A AAC-LC）"
	}
	if len(data) >= 4 && string(data[0:4]) == "fLaC" {
		return "FLAC 不是游戏支持的格式（bgm/pre 只支持 M4A AAC-LC）"
	}
	if len(data) >= 4 && isMP3Data(data) {
		return "MP3 不是游戏支持的格式（bgm/pre 只支持 M4A AAC-LC）"
	}
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return "不是 M4A（MP4）容器，游戏只支持 M4A AAC-LC"
	}
	if string(data[8:12]) != "mp42" {
		return fmt.Sprintf("ftyp 主 brand 不是 mp42（实际为 %q）", string(data[8:12]))
	}
	var (
		hasAudio bool
		channels int
		rate     int
		asc      []byte
		objType  byte
	)
	bad := ""
	var walk func(base, end, depth int) bool
	walk = func(base, end, depth int) bool {
		pos := base
		for pos+8 <= end {
			size := int(binary.BigEndian.Uint32(data[pos:]))
			typ := string(data[pos+4 : pos+8])
			hdr := 8
			if size == 1 {
				if pos+16 > end {
					return false
				}
				size64 := binary.BigEndian.Uint64(data[pos+8:])
				if size64 > uint64(end-pos) {
					return false
				}
				size = int(size64)
				hdr = 16
			} else if size == 0 {
				size = end - pos
			}
			if size < hdr || pos+size > end {
				return false
			}
			switch typ {
			case "edts", "elst":
				if bad == "" {
					bad = "包含 edts/elst（edit list），客户端会解码失败"
				}
				return false
			case "sgpd", "sbgp":
				if bad == "" {
					bad = "包含 sgpd/sbgp，客户端会解码失败"
				}
				return false
			case "moov", "trak", "mdia", "minf", "stbl", "udta":
				if depth < 12 && !walk(pos+hdr, pos+size, depth+1) {
					return false
				}
			case "meta":
				if depth < 12 && pos+hdr+4 <= pos+size && !walk(pos+hdr+4, pos+size, depth+1) {
					return false
				}
			case "stsd":
				// version/flags(4) + entry_count(4)，随后是 sample entry 列表
				if pos+hdr+8 <= pos+size {
					ep := pos + hdr + 8
					for ep+8 <= pos+size {
						esize := int(binary.BigEndian.Uint32(data[ep:]))
						etype := string(data[ep+4 : ep+8])
						if esize < 8 || ep+esize > pos+size {
							break
						}
						if etype == "mp4a" && esize >= 36 {
							hasAudio = true
							channels = int(binary.BigEndian.Uint16(data[ep+24:]))
							rate = int(binary.BigEndian.Uint32(data[ep+32:]) >> 16)
							// 子 box（esds 等）从 mp4a 起始 + 36 开始
							cp := ep + 36
							for cp+8 <= ep+esize {
								csize := int(binary.BigEndian.Uint32(data[cp:]))
								ctype := string(data[cp+4 : cp+8])
								if csize < 8 || cp+csize > ep+esize {
									break
								}
								if ctype == "esds" && csize >= 12 {
									objType, asc = parseEsds(data[cp+8 : cp+csize])
								}
								cp += csize
							}
						}
						ep += esize
					}
				}
			}
			pos += size
		}
		return true
	}
	walk(0, len(data), 0)
	if !hasAudio {
		return "没有找到 AAC（mp4a）音轨"
	}
	if channels != GameChannels {
		return fmt.Sprintf("声道数为 %d，游戏要求立体声 2 声道", channels)
	}
	if rate != GameSampleRate {
		return fmt.Sprintf("采样率为 %d Hz，游戏要求 44100 Hz", rate)
	}
	if objType != 0x40 {
		return fmt.Sprintf("esds 编码类型为 0x%02x，游戏要求 AAC（0x40）", objType)
	}
	if len(asc) < 2 {
		return "缺少 AudioSpecificConfig"
	}
	aot := asc[0] >> 3
	sfi := (asc[0]&0x07)<<1 | asc[1]>>7
	chanCfg := (asc[1] >> 3) & 0x0F
	if aot != 2 {
		return fmt.Sprintf("AAC 类型不是 AAC-LC（AudioObjectType=%d）", aot)
	}
	if sfi != 4 {
		return fmt.Sprintf("AudioSpecificConfig 采样率索引为 %d，游戏要求 4（44100 Hz）", sfi)
	}
	if chanCfg != 2 {
		return fmt.Sprintf("AudioSpecificConfig 声道配置为 %d，游戏要求 2", chanCfg)
	}
	return bad
}

// parseEsds 解析 esds 负载（跳过 4 字节 version/flags），取出 objectTypeIndication
// 与 DecoderSpecificInfo（ASC）。描述符长度按 7 位续接（最多 4 字节）解析，
// 并逐层进入 ES_Descriptor(0x03) → DecoderConfigDescriptor(0x04) → DecoderSpecificInfo(0x05)。
func parseEsds(esds []byte) (objType byte, asc []byte) {
	readDesc := func(b []byte, pos int) (tag byte, body []byte, next int, ok bool) {
		if pos >= len(b) {
			return 0, nil, pos, false
		}
		tag = b[pos]
		pos++
		n := 0
		for i := 0; i < 4; i++ {
			if pos >= len(b) {
				return 0, nil, pos, false
			}
			c := b[pos]
			pos++
			n = n<<7 | int(c&0x7f)
			if c&0x80 == 0 {
				break
			}
		}
		if pos+n > len(b) {
			n = len(b) - pos
		}
		return tag, b[pos : pos+n], pos + n, true
	}
	var scan func(b []byte)
	scan = func(b []byte) {
		pos := 0
		for pos < len(b) {
			tag, body, next, ok := readDesc(b, pos)
			if !ok {
				break
			}
			pos = next
			switch tag {
			case 0x03: // ES_Descriptor
				if len(body) < 3 {
					continue
				}
				flags := body[2]
				p := 3
				if flags&0x80 != 0 { // streamDependenceFlag
					p += 2
				}
				if flags&0x40 != 0 && p < len(body) { // URL_Flag
					p += 1 + int(body[p])
				}
				if flags&0x20 != 0 { // OCRstreamFlag
					p += 2
				}
				if p < len(body) {
					scan(body[p:])
				}
			case 0x04: // DecoderConfigDescriptor
				if len(body) >= 13 {
					objType = body[0]
					scan(body[13:])
				}
			case 0x05: // DecoderSpecificInfo
				asc = body
			}
		}
	}
	if len(esds) > 4 {
		scan(esds[4:])
	}
	return objType, asc
}

// memWriteSeeker 是供 m4a.Writer 使用的内存可写可定位缓冲。
type memWriteSeeker struct {
	buf []byte
	pos int64
}

func (m *memWriteSeeker) Write(p []byte) (int, error) {
	need := int(m.pos) + len(p)
	if need > len(m.buf) {
		grown := make([]byte, need, need+need/4+1024)
		copy(grown, m.buf)
		m.buf = grown
	}
	copy(m.buf[m.pos:], p)
	m.pos += int64(len(p))
	return len(p), nil
}

func (m *memWriteSeeker) Seek(offset int64, whence int) (int64, error) {
	var np int64
	switch whence {
	case io.SeekStart:
		np = offset
	case io.SeekCurrent:
		np = m.pos + offset
	case io.SeekEnd:
		np = int64(len(m.buf)) + offset
	default:
		return 0, errors.New("audio: 非法 Seek")
	}
	if np < 0 {
		return 0, errors.New("audio: Seek 越界")
	}
	m.pos = np
	return np, nil
}

// EncodeGameM4A 把已解码 PCM 转成游戏客户端可播放的 M4A：
// AAC-LC、44.1 kHz、立体声、384 kbps（原 128 kbps 的 3 倍），ftyp 主 brand mp42，无 edts/sgpd/sbgp，
// AudioSpecificConfig = 12 10。全程纯 Go（go-aac 编码 + go-m4a 封装），不依赖 ffmpeg。
func EncodeGameM4A(dec *DecodedAudio) ([]byte, error) {
	if dec == nil || dec.Frames <= 0 || len(dec.Channels) == 0 || dec.SampleRate <= 0 {
		return nil, errors.New("audio: 没有可编码的音频数据")
	}
	pcm := pcm44100Stereo16(dec)
	cfg := goaacpcm.Config{
		SampleRate: GameSampleRate,
		BitDepth:   16,
		Channels:   GameChannels,
		Bitrate:    GameBitrate,
	}
	var adts bytes.Buffer
	if err := goaacpcm.EncodeInterleaved(&adts, cfg, pcm); err != nil {
		return nil, fmt.Errorf("audio: AAC 编码失败: %w", err)
	}
	frames, err := splitADTSFrames(adts.Bytes())
	if err != nil {
		return nil, err
	}
	if len(frames) == 0 {
		return nil, errors.New("audio: AAC 编码没有输出帧")
	}
	ws := &memWriteSeeker{buf: make([]byte, 0, len(adts.Bytes()))}
	w, err := m4a.NewWriter(ws, m4a.WriterConfig{
		SampleRate:   GameSampleRate,
		Channels:     GameChannels,
		ASC:          []byte{0x12, 0x10}, // AAC-LC / 44.1 kHz / 2ch
		EncoderDelay: m4a.NoEdit,         // 不写 edts/elst
		Brand:        "mp42",
	})
	if err != nil {
		return nil, fmt.Errorf("audio: 创建 M4A 失败: %w", err)
	}
	for _, fr := range frames {
		if err := w.WriteFrame(fr); err != nil {
			return nil, fmt.Errorf("audio: 写入 M4A 帧失败: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("audio: 完成 M4A 失败: %w", err)
	}
	return ws.buf, nil
}

// pcm44100Stereo16 把任意采样率/声道的 PCM 转成 44.1 kHz 立体声 16-bit 小端交错 PCM。
// 单声道复制到双声道，多于双声道取前两路；采样率不同用线性插值重采样。
func pcm44100Stereo16(dec *DecodedAudio) []byte {
	n := dec.Frames
	l := dec.Channels[0]
	r := l
	if len(dec.Channels) > 1 {
		r = dec.Channels[1]
	}
	outN := n
	if dec.SampleRate != GameSampleRate {
		outN = int(math.Round(float64(n) * float64(GameSampleRate) / float64(dec.SampleRate)))
		if outN < 1 {
			outN = 1
		}
	}
	out := make([]byte, outN*4)
	put := func(i int, lv, rv float64) {
		clamp := func(v float64) int16 {
			v *= 32767
			if v > 32767 {
				v = 32767
			}
			if v < -32768 {
				v = -32768
			}
			return int16(v)
		}
		binary.LittleEndian.PutUint16(out[i*4:], uint16(clamp(lv)))
		binary.LittleEndian.PutUint16(out[i*4+2:], uint16(clamp(rv)))
	}
	if dec.SampleRate == GameSampleRate {
		for i := 0; i < outN; i++ {
			j := i
			if j >= n {
				j = n - 1
			}
			put(i, float64(l[j]), float64(r[j]))
		}
		return out
	}
	ratio := float64(dec.SampleRate) / float64(GameSampleRate)
	for i := 0; i < outN; i++ {
		sp := float64(i) * ratio
		i0 := int(sp)
		frac := sp - float64(i0)
		i1 := i0 + 1
		if i0 >= n {
			i0, i1, frac = n-1, n-1, 0
		}
		if i1 >= n {
			i1 = n - 1
		}
		lv := float64(l[i0])*(1-frac) + float64(l[i1])*frac
		rv := float64(r[i0])*(1-frac) + float64(r[i1])*frac
		put(i, lv, rv)
	}
	return out
}

// splitADTSFrames 把 go-aac 输出的 ADTS 流拆成裸 AAC-LC 访问单元（去掉每帧 ADTS 头）。
func splitADTSFrames(b []byte) ([][]byte, error) {
	var out [][]byte
	for pos := 0; pos+7 <= len(b); {
		if b[pos] != 0xFF || b[pos+1]&0xF6 != 0xF0 {
			return nil, fmt.Errorf("audio: ADTS 同步字错误（偏移 %d）", pos)
		}
		hdr := 7
		if b[pos+1]&0x01 == 0 { // protection_absent=0 时有 2 字节 CRC
			hdr = 9
		}
		frameLen := int(b[pos+3]&0x03)<<11 | int(b[pos+4])<<3 | int(b[pos+5])>>5
		if frameLen < hdr || pos+frameLen > len(b) {
			return nil, fmt.Errorf("audio: ADTS 帧长度非法（偏移 %d，长度 %d）", pos, frameLen)
		}
		out = append(out, b[pos+hdr:pos+frameLen])
		pos += frameLen
	}
	return out, nil
}
