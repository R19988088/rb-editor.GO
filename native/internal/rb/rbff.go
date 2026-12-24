package rb

import (
	"encoding/binary"
	"errors"
	"math"
)

// RbChain 是 RBFF 的 chain 块。
type RbChain struct {
	Last int
	Next int
	Seg  int
	Time int
}

// RbNote 是 RBFF 里的音符记录。
type RbNote struct {
	Index            int
	StartTime        int
	FlyTime          int
	HitTime          int
	Number           int
	FromNote         int
	Reflect          []int
	SameTimeReflects int
	Color            int
	IsTop            int
	Type             int
	LongTime         int
	Position         int
	VoFlag           int
	Flags            int
	Chain            *RbChain
	// BeatPhase 仅 v20 使用：音符 body+16 字节，命中时刻在拍内的相位（1/48 拍量化，0..47）。
	// 2026-12-21 全量核对悠久还原 613 包 / 1839 张 v20：BPM 恒定的 4590 颗音符 100% 等于
	// round(frac(hit×bpm/60000)×48)%48；属于由时间+BPM 派生的冗余字段，解析保留以便原样回写。
	BeatPhase int
}

// RbBpm 是 RBFF 里的 BPM 事件。
type RbBpm struct {
	Time int
	Bpm  float64
}

// RbSlide 是 RBFF 的 slide 段表记录。
type RbSlide struct {
	Number int
	Seg    int
	Lane   int
	Time   int
	Fly    int
}

// RbSwitchCP 是 RBFF v20 Switch SOP 检查点（_vlg_rf_parse 0x9d74–0xa110）。
type RbSwitchCP struct {
	Parent int // 所属 Switch 音符 number
	Seq    int // 该音符内的检查点序号
	Time   int // 绝对命中时间（i32[+4] + i32[+8]）
	Route  int // 低 2 位路线码 0..3（i32[+0xc]）
}

// RbChart 是解析后的 RBFF 谱面。
type RbChart struct {
	Version  int
	Bpm      float64
	EndTime  int
	Notes    []RbNote
	Bpms     []RbBpm
	Slides   []RbSlide
	SwitchCP []RbSwitchCP // v20 专属
}

// ParseRbff 解析 RBFF 二进制。
//
// 版本 6/7 是初代（RB 1.x）的旧布局：32 字节头 + 每条 40 字节的定长音符记录，
// 没有显式的轨道与长按长度，交给 parseRbffLegacy 处理；版本 8 以上走现行布局；
// 版本 20（ReflecBeat 2.1 / IPA libvalanga）有独立字段布局，走 parseRbffV20。
func ParseRbff(buf []byte) (*RbChart, error) {
	if len(buf) < 8 || string(buf[0:4]) != "RBFF" {
		return nil, errors.New("不是 RBFF 谱面")
	}
	le := binary.LittleEndian
	version := int(le.Uint32(buf[4:]))
	if version >= 6 && version <= 7 {
		return parseRbffLegacy(buf)
	}
	if version == 20 {
		return parseRbffV20(buf)
	}
	if len(buf) < 44 {
		return nil, errors.New("RBFF 截断")
	}
	bpm := float64(math.Float32frombits(le.Uint32(buf[16:])))
	endTime := int(int32(le.Uint32(buf[20:])))
	noteCount := int(le.Uint16(buf[28:]))
	bpmCount := int(le.Uint16(buf[30:]))
	slideCount := int(int32(le.Uint32(buf[36:])))

	notes := make([]RbNote, 0, noteCount)
	off := 44
	for i := 0; i < noteCount; i++ {
		if off+14 > len(buf) {
			return nil, errors.New("RBFF 截断")
		}
		startTime := int(int32(le.Uint32(buf[off:])))
		flyTime := int(le.Uint32(buf[off+4:]))
		number := int(le.Uint16(buf[off+8:]))
		fromNote := int(le.Uint16(buf[off+10:]))
		reflectNum := int(le.Uint16(buf[off+12:]))
		off += 14
		reflect := make([]int, 0, reflectNum)
		for r := 0; r < reflectNum; r++ {
			if off+2 > len(buf) {
				return nil, errors.New("RBFF 截断")
			}
			reflect = append(reflect, int(le.Uint16(buf[off:])))
			off += 2
		}
		if off+24 > len(buf) {
			return nil, errors.New("RBFF 截断")
		}
		sameTimeReflects := int(buf[off])
		color := int(buf[off+1])
		isTop := int(buf[off+2])
		typ := int(buf[off+3])
		off += 4
		longTime := int(le.Uint16(buf[off:]))
		position := int(le.Uint16(buf[off+2:]))
		voFlag := int(le.Uint16(buf[off+4:]))
		off += 8
		flags := int(le.Uint32(buf[off:]))
		off += 4
		off += 1
		off += 7
		var chain *RbChain
		if flags&0x08 != 0 {
			if off+12 > len(buf) {
				return nil, errors.New("RBFF 截断")
			}
			chain = &RbChain{
				Last: int(le.Uint16(buf[off:])),
				Next: int(le.Uint16(buf[off+2:])),
				Seg:  int(buf[off+4]),
				Time: int(le.Uint16(buf[off+6:])),
			}
			off += 12
		}
		notes = append(notes, RbNote{
			Index:            i,
			StartTime:        startTime,
			FlyTime:          flyTime,
			HitTime:          startTime + flyTime,
			Number:           number,
			FromNote:         fromNote,
			Reflect:          reflect,
			SameTimeReflects: sameTimeReflects,
			Color:            color,
			IsTop:            isTop,
			Type:             typ,
			LongTime:         longTime,
			Position:         position,
			VoFlag:           voFlag,
			Flags:            flags,
			Chain:            chain,
		})
	}

	bpms := make([]RbBpm, 0, bpmCount)
	for i := 0; i < bpmCount; i++ {
		if off+20 > len(buf) {
			return nil, errors.New("RBFF 截断")
		}
		time := int(int32(le.Uint32(buf[off+4:])))
		value := float64(math.Float32frombits(le.Uint32(buf[off+16:])))
		bpms = append(bpms, RbBpm{Time: time, Bpm: value})
		off += 36
	}

	slides := make([]RbSlide, 0, slideCount)
	for i := 0; i < slideCount; i++ {
		if off+16 > len(buf) {
			return nil, errors.New("RBFF 截断")
		}
		slides = append(slides, RbSlide{
			Number: int(le.Uint16(buf[off:])),
			Seg:    int(le.Uint16(buf[off+2:])),
			Lane:   int(buf[off+4]),
			Time:   int(int32(le.Uint32(buf[off+8:]))),
			Fly:    int(le.Uint16(buf[off+12:])),
		})
		off += 16
	}

	return &RbChart{Version: version, Bpm: bpm, EndTime: endTime, Notes: notes, Bpms: bpms, Slides: slides}, nil
}

// RbffLegacyHeaderSize 是版本 6/7 的头部长度。
const RbffLegacyHeaderSize = 32

// RbffLegacyNoteStride 是版本 6/7 每条音符记录的固定长度。
const RbffLegacyNoteStride = 40

// parseRbffLegacy 解析版本 6/7（初代 RB / RB plus 早期曲包）的谱面。
//
// 布局（对应 RbffChartNote，40 字节小端定长记录）：
//
//	+0x00 int32  tA            音符出现（spawn）时间，可为负
//	+0x04 int32  tB            飞行时长，命中时间 = tA + tB
//	+0x08 int16  noteId        音符编号（与数组下标一致）
//	+0x0a int16  linkStart     所属链的起始音符编号，-1 表示无
//	+0x0c int8   kind          同一次出现里的到达序号（0..4）
//	+0x0d int8   pointCount    目标（reflect）个数，0..8
//	+0x0e int16[8] pathPoints  目标音符编号，未使用为 -1
//	+0x1e int8   side          0 = 1P（红）/ 1 = 2P（蓝）
//	+0x1f int8   type          0 普通 / 1 链尾 / 2 侧向对象
//	+0x20 int8   holdFlag      长按标记
//	+0x21 int8   reserved
//	+0x22 int16  chainLink     链链接
//	+0x24 int16  chainPartner  链伙伴
//	+0x26 int16  reserved
//
// 旧布局不含轨道号与长按长度（这两个由游戏运行时推导），因此这里把 position 置为
// 0xffff：ChartToNotes 对 version <= 11 的谱面会走「随机轨道」分配，与网页版对旧版本
// 的处理一致。
func parseRbffLegacy(buf []byte) (*RbChart, error) {
	le := binary.LittleEndian
	if len(buf) < RbffLegacyHeaderSize {
		return nil, errors.New("RBFF 截断")
	}
	version := int(le.Uint32(buf[4:]))
	bpm := float64(math.Float32frombits(le.Uint32(buf[16:])))
	noteCount := int(le.Uint32(buf[20:]))
	endTime := int(int32(le.Uint32(buf[24:])))
	if noteCount < 0 || RbffLegacyHeaderSize+noteCount*RbffLegacyNoteStride > len(buf) {
		return nil, errors.New("RBFF 截断")
	}
	notes := make([]RbNote, 0, noteCount)
	for i := 0; i < noteCount; i++ {
		off := RbffLegacyHeaderSize + i*RbffLegacyNoteStride
		startTime := int(int32(le.Uint32(buf[off:])))
		flyTime := int(int32(le.Uint32(buf[off+4:])))
		number := int(le.Uint16(buf[off+8:]))
		linkStart := int(le.Uint16(buf[off+10:]))
		pointCount := int(int8(buf[off+13]))
		side := int(int8(buf[off+30]))
		typ := int(int8(buf[off+31]))
		holdFlag := int(int8(buf[off+32]))
		reflect := make([]int, 0, 8)
		for r := 0; r < 8 && r < pointCount; r++ {
			v := int(le.Uint16(buf[off+14+2*r:]))
			if v == 0xffff {
				break
			}
			reflect = append(reflect, v)
		}
		// 旧格式不记录长按长度与侧向路径，统一按普通音符呈现（时间/颜色/目标完整保留），
		// 避免凭空画出长度错误的长按条。
		n := RbNote{
			Index:            i,
			StartTime:        startTime,
			FlyTime:          flyTime,
			HitTime:          startTime + flyTime,
			Number:           number,
			FromNote:         0xffff,
			Reflect:          reflect,
			SameTimeReflects: 0,
			Color:            side,
			IsTop:            0,
			Type:             0,
			LongTime:         0,
			Position:         0xffff,
			VoFlag:           0,
			Flags:            0,
		}
		_ = holdFlag
		_ = typ
		if linkStart >= 0 && linkStart != number {
			n.FromNote = linkStart
		}
		notes = append(notes, n)
	}
	return &RbChart{Version: version, Bpm: bpm, EndTime: endTime, Notes: notes}, nil
}
