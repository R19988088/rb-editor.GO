package rb

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestParseRbffV20SkipsNonBPMEvents 回归：悠久还原 v20 谱面的中段事件表混有 type=4 非 BPM 事件
// （+0x10 f32 恒为 0，time 甚至可为负），只有 type=3 才携带 BPM。
// 旧实现把所有中段事件都当 BPM 并校验 f32>0，导致 613 个悠久还原 .rb 全部解析失败。
func TestParseRbffV20SkipsNonBPMEvents(t *testing.T) {
	notes := []v20NoteSpec{{start: -900, fly: 1200, typ: 0, pos: 2}}
	events := [][2]uint32{
		{3, 500},        // type=3 → BPM 150.5
		{4, 370},        // type=4 → 非 BPM（value=0）
		{4, 0xFFFFFFFA}, // type=4 → time=-6（DEADLOCK -Out Of Reach- 等谱面实测）
	}
	raw := buildV20Chart(t, notes, events, nil)
	eventOff := 44 + 14 + 24 // 1 颗普通音符无反射/chain
	le := binary.LittleEndian
	// 其余字段与真实悠久还原事件一致：+0x0c 常量 3，+0x10 为 0，seq 全局递增。
	for i, ev := range events {
		o := eventOff + i*36
		le.PutUint16(raw[o+2:], uint16(i))
		le.PutUint32(raw[o+12:], 3)
		if ev[0] != 3 {
			le.PutUint32(raw[o+16:], math.Float32bits(0))
		}
	}
	c, err := ParseRbff(raw)
	if err != nil {
		t.Fatalf("ParseRbff 应跳过 type=4 非 BPM 事件: %v", err)
	}
	if c.Version != 20 || len(c.Notes) != 1 {
		t.Fatalf("基本结构异常: ver=%d notes=%d", c.Version, len(c.Notes))
	}
	if len(c.Bpms) != 1 || c.Bpms[0].Time != 500 || math.Abs(c.Bpms[0].Bpm-150.5) > 1e-4 {
		t.Fatalf("只应解析出 type=3 的 1 条 BPM: %+v", c.Bpms)
	}

	// type=3 自身的非法 BPM（0/负）仍要拒绝，不能把真 BPM 事件静默吞掉。
	bad := buildV20Chart(t, notes, [][2]uint32{{3, 500}}, nil)
	le.PutUint32(bad[eventOff+16:], math.Float32bits(0))
	if _, err := ParseRbff(bad); err == nil {
		t.Fatal("type=3 且 bpm=0 应拒绝")
	}
}
