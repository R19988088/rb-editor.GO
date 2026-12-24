package rb

import (
	"encoding/binary"
	"errors"
	"math"
)

// RBFF v20（ReflecBeat 2.1 / iOS libvalanga `_vlg_rf_parse` 0x8ef0–0xa278）解析。
//
// 头部 44 字节（小端）：
//
//	+0x00 "RBFF"
//	+0x04 u32 version = 20
//	+0x10 f32 BPM（有限且 > 0）
//	+0x14 i32 结束时间（>= 0）
//	+0x1c u16 noteCount（< 0x8000）
//	+0x1e u16 中段事件数（< 0x8000，每条 0x24 字节）
//	+0x20 u16 兼容上限（<= noteCount）
//	+0x24 u16 Switch SOP 检查点数（< 0x8000，每条 0x10 字节）
//	+0x2c 音符记录起点
//
// 音符记录：
//
//	头 14 字节：i32 startTime、i32 flyTime、i16 number（=遍历序号）、i16 fromNote（-1 或合法 id）、
//	           i16 reflectCount（0..64）、i16 reflect[reflectCount]
//	body 24 字节：u8 sameTimeReflects、u8 color(0/1)、u8 isTop(0/1)、u8 type、i16 longTime(>=0)、
//	             i16 position、4B 未读、u8 flag（bit3=后随 12B chain 块，bit4=BigBang 必需）、11B 未读
//	可选 chain 块 12 字节（flag&8）：i16 last、i16 next（-1 或合法 id）、u8 seg、u16 time、5B 未读
//
// type 合法值：0/1 普通/长按（position -4..isTop?2:6）；3 BigBang；4 Switch。
// BigBang：isTop=0、from=-1、reflect=0、longTime=0、flag&0x10、position ∈ {0,1,3,5,6}；
//
//	其中 0/6 走大号素材（obj_bigbang_big_*），1/3/5 走小号素材（obj_bigbang_small_*）。
//
// Switch：isTop=0、from=-1、reflect=0、position 0..6；checkpoints 由表尾 SOP 表给出。
// 中段事件 0x24 字节（头部 +0x1e 是事件总数，不限 BPM）：
//
//	+0x00 u16 type：3 = BPM 变速（+0x04 i32 time、+0x10 f32 bpm）；
//	               4 = 非 BPM 事件（悠久还原包全为 value=0，time 可为小节/拍时刻，跳过）。
//	其余字段（+0x02 seq、+0x0c 常量 3 等）解析 BPM 不需要。
//
// 2026-12-21 全量核对「动感弹珠 rb 谱面\悠久还原」613 个 .rb / 1839 张 v20 谱面：
// 中段事件 type 3（BPM，48–573，全部 >0）2930 条、type 4（value=0）6529 条；
// 旧版把所有中段事件都当 BPM 并要求 +0x10 f32 >0，导致 type 4 一律报
// `unsupported mid-table event`，三个难度全失败 → 导入弹「包里没有解析出谱面」。
// SOP 表 0x10 字节：i16 parentId、i16 seq、i32 delta、i32 base、i32 route(0..3)；
//
//	time = delta + base（i32），且 time > parent hitTime；同一 parent 的条目必须连续且 seq 从 0 递增；
//	表后不得有剩余字节。
func parseRbffV20(buf []byte) (*RbChart, error) {
	le := binary.LittleEndian
	const headerSize = 44
	if len(buf) < headerSize {
		return nil, errors.New("invalid RBFF v20 header")
	}
	// libvalanga: 单文件上限 16MiB
	if len(buf) > 0x1000000 {
		return nil, errors.New("RBFF exceeds size limit")
	}
	bpmBits := le.Uint32(buf[16:])
	bpm := float64(math.Float32frombits(bpmBits))
	if math.IsNaN(bpm) || math.IsInf(bpm, 0) || bpm <= 0 {
		return nil, errors.New("invalid chart timing")
	}
	endTime := int(int32(le.Uint32(buf[20:])))
	if endTime < 0 {
		return nil, errors.New("invalid chart timing")
	}
	noteCount := int(le.Uint16(buf[28:]))
	eventCount := int(le.Uint16(buf[30:]))
	limit := int(le.Uint16(buf[32:]))
	cpCount := int(le.Uint16(buf[36:]))
	if noteCount >= 0x8000 || eventCount >= 0x8000 || cpCount >= 0x8000 || limit > noteCount {
		return nil, errors.New("count exceeds native reader capacity")
	}

	notes := make([]RbNote, 0, noteCount)
	off := headerSize
	for i := 0; i < noteCount; i++ {
		if off+14 > len(buf) {
			return nil, errors.New("truncated RBFF record")
		}
		startTime := int(int32(le.Uint32(buf[off:])))
		flyTime := int(int32(le.Uint32(buf[off+4:])))
		number := int(int16(le.Uint16(buf[off+8:])))
		fromNote := int(int16(le.Uint16(buf[off+10:])))
		reflectNum := int(int16(le.Uint16(buf[off+12:])))
		off += 14
		if number != i {
			return nil, errors.New("invalid note number")
		}
		if reflectNum < 0 || reflectNum > 64 {
			return nil, errors.New("invalid reflection count")
		}
		if fromNote != -1 && (fromNote < 0 || fromNote >= i) {
			return nil, errors.New("invalid reflection source")
		}
		if off+2*reflectNum > len(buf) {
			return nil, errors.New("truncated RBFF record")
		}
		reflect := make([]int, 0, reflectNum)
		for r := 0; r < reflectNum; r++ {
			v := int(int16(le.Uint16(buf[off+2*r:])))
			if v < 0 || v >= noteCount {
				return nil, errors.New("invalid reflection target")
			}
			reflect = append(reflect, v)
		}
		off += 2 * reflectNum

		if off+24 > len(buf) {
			return nil, errors.New("truncated RBFF record")
		}
		body := off
		sameTimeReflects := int(buf[body])
		color := int(buf[body+1])
		isTop := int(buf[body+2])
		typ := int(buf[body+3])
		longTime := int(int16(le.Uint16(buf[body+4:])))
		position := int(int16(le.Uint16(buf[body+6:])))
		voFlag := int(le.Uint16(buf[body+8:]))
		flag := int(buf[body+12])
		beatPhase := int(buf[body+16])
		if color > 1 || isTop > 1 {
			return nil, errors.New("invalid note color")
		}
		if longTime < 0 {
			return nil, errors.New("invalid long time")
		}
		switch typ {
		case 3: // BigBang
			if isTop != 0 || fromNote != -1 || reflectNum != 0 || longTime != 0 || flag&0x10 == 0 {
				return nil, errors.New("unsupported BigBang route")
			}
			switch position {
			case 0, 1, 3, 5, 6:
			default:
				return nil, errors.New("invalid BigBang position")
			}
		case 4: // Switch
			if isTop != 0 || fromNote != -1 || reflectNum != 0 || position < 0 || position > 6 {
				return nil, errors.New("unsupported Switch route")
			}
		case 0, 1: // 普通 / 长按
			maxPos := 6
			if isTop != 0 {
				maxPos = 2
			}
			if position < -4 || position > maxPos {
				return nil, errors.New("invalid ordinary position")
			}
		default:
			return nil, errors.New("unsupported v20 note type")
		}
		hit64 := int64(startTime) + int64(flyTime)
		if hit64 < math.MinInt32 || hit64 > math.MaxInt32 {
			return nil, errors.New("note time overflow")
		}
		off = body + 24

		var chain *RbChain
		if flag&0x08 != 0 {
			if off+12 > len(buf) {
				return nil, errors.New("truncated RBFF record")
			}
			last := int(int16(le.Uint16(buf[off:])))
			next := int(int16(le.Uint16(buf[off+2:])))
			if last < -1 || last >= noteCount || next < -1 || next >= noteCount {
				return nil, errors.New("invalid chain link")
			}
			lastU, nextU := 0xffff, 0xffff
			if last >= 0 {
				lastU = last
			}
			if next >= 0 {
				nextU = next
			}
			chain = &RbChain{
				Last: lastU,
				Next: nextU,
				Seg:  int(buf[off+4]),
				Time: int(le.Uint16(buf[off+6:])),
			}
			off += 12
		}

		fromU := 0xffff
		if fromNote >= 0 {
			fromU = fromNote
		}
		notes = append(notes, RbNote{
			Index:            i,
			StartTime:        startTime,
			FlyTime:          flyTime,
			HitTime:          int(hit64),
			Number:           number,
			FromNote:         fromU,
			Reflect:          reflect,
			SameTimeReflects: sameTimeReflects,
			Color:            color,
			IsTop:            isTop,
			Type:             typ,
			LongTime:         longTime,
			Position:         position,
			VoFlag:           voFlag,
			Flags:            flag,
			Chain:            chain,
			BeatPhase:        beatPhase,
		})
	}

	// 中段事件（每条 0x24 字节）：头部 +0x1e 是事件总数，只有 type==3 才是 BPM 变速；
	// type 4 等非 BPM 事件在悠久还原 v20 中 value 恒为 0（time 甚至可为负），必须原样跳过。
	bpms := make([]RbBpm, 0, eventCount)
	for i := 0; i < eventCount; i++ {
		if off+36 > len(buf) {
			return nil, errors.New("truncated RBFF record")
		}
		evType := int(le.Uint16(buf[off:]))
		if evType == 3 {
			time := int(int32(le.Uint32(buf[off+4:])))
			value := float64(math.Float32frombits(le.Uint32(buf[off+16:])))
			if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
				return nil, errors.New("unsupported mid-table event")
			}
			bpms = append(bpms, RbBpm{Time: time, Bpm: value})
		}
		off += 36
	}

	// Switch SOP 检查点表。
	cps := make([]RbSwitchCP, 0, cpCount)
	cpCnt := make([]int, noteCount)
	cpFirst := make([]int, noteCount)
	for i := 0; i < noteCount; i++ {
		cpFirst[i] = -1
	}
	for i := 0; i < cpCount; i++ {
		if off+16 > len(buf) {
			return nil, errors.New("truncated RBFF record")
		}
		parent := int(int16(le.Uint16(buf[off:])))
		seq := int(int16(le.Uint16(buf[off+2:])))
		delta := int(int32(le.Uint32(buf[off+4:])))
		base := int(int32(le.Uint32(buf[off+8:])))
		route := int(int32(le.Uint32(buf[off+12:])))
		if parent < 0 || parent >= noteCount || notes[parent].Type != 4 {
			return nil, errors.New("invalid Switch SOP parent")
		}
		if seq != cpCnt[parent] {
			return nil, errors.New("invalid Switch SOP sequence")
		}
		if cpCnt[parent] == 0 {
			cpFirst[parent] = i
		} else if cpFirst[parent]+cpCnt[parent] != i {
			return nil, errors.New("invalid Switch SOP sequence")
		}
		// 实机语料（如 1k18_broken_w.ply）中 delta 可以是负数：base 是基准时刻（约 2304），
		// delta = 检查点相对基准的提前量，绝对时间仍是 base+delta；只校验结果晚于父音符命中时刻。
		if route < 0 || route&^3 != 0 {
			return nil, errors.New("invalid Switch SOP route")
		}
		t64 := int64(base) + int64(delta)
		if t64 < math.MinInt32 || t64 > math.MaxInt32 {
			return nil, errors.New("Switch SOP time overflow")
		}
		ct := int(t64)
		if ct <= notes[parent].HitTime {
			return nil, errors.New("Switch SOP time not after parent")
		}
		cps = append(cps, RbSwitchCP{Parent: parent, Seq: seq, Time: ct, Route: route})
		cpCnt[parent]++
		off += 16
	}
	for i := range notes {
		if notes[i].Type == 4 && cpCnt[i] == 0 {
			return nil, errors.New("Switch has no tail checkpoint")
		}
	}
	if off != len(buf) {
		return nil, errors.New("trailing bytes after RBFF v20")
	}
	return &RbChart{Version: 20, Bpm: bpm, EndTime: endTime, Notes: notes, Bpms: bpms, Slides: []RbSlide{}, SwitchCP: cps}, nil
}
