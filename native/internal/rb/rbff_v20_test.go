package rb

import (
	"encoding/binary"
	"math"
	"testing"

	"rbeditor/internal/chart"
)

type v20NoteSpec struct {
	start, fly int32
	from       int16
	fromSet    bool
	reflect    []int16
	same       uint8
	color      uint8
	top        uint8
	typ        uint8
	long       int16
	pos        int16
	vo         uint16
	flag       uint8
	phase      uint8
	chainLast  int16
	chainNext  int16
	chainSeg   uint8
	chainTime  uint16
}

func buildV20Chart(t *testing.T, notes []v20NoteSpec, events [][2]uint32, cps [][5]int32) []byte {
	t.Helper()
	buf := make([]byte, 44)
	copy(buf, "RBFF")
	le := binary.LittleEndian
	le.PutUint32(buf[4:], 20)
	le.PutUint32(buf[16:], math.Float32bits(150))
	le.PutUint32(buf[20:], 60000)
	le.PutUint16(buf[28:], uint16(len(notes)))
	le.PutUint16(buf[30:], uint16(len(events)))
	le.PutUint16(buf[32:], 0)
	le.PutUint16(buf[36:], uint16(len(cps)))
	u16 := func(v int16) []byte { b := make([]byte, 2); le.PutUint16(b, uint16(v)); return b }
	u32 := func(v uint32) []byte { b := make([]byte, 4); le.PutUint32(b, v); return b }
	for i, n := range notes {
		buf = append(buf, u32(uint32(n.start))...)
		buf = append(buf, u32(uint32(n.fly))...)
		buf = append(buf, u16(int16(i))...)
		from := int16(-1)
		if n.fromSet {
			from = n.from
		}
		buf = append(buf, u16(from)...)
		buf = append(buf, u16(int16(len(n.reflect)))...)
		for _, r := range n.reflect {
			buf = append(buf, u16(r)...)
		}
		body := make([]byte, 24)
		body[0] = n.same
		body[1] = n.color
		body[2] = n.top
		body[3] = n.typ
		le.PutUint16(body[4:], uint16(n.long))
		le.PutUint16(body[6:], uint16(n.pos))
		le.PutUint16(body[8:], n.vo)
		body[12] = n.flag
		body[16] = n.phase
		buf = append(buf, body...)
		if n.flag&0x08 != 0 {
			ch := make([]byte, 12)
			le.PutUint16(ch[0:], uint16(n.chainLast))
			le.PutUint16(ch[2:], uint16(n.chainNext))
			ch[4] = n.chainSeg
			le.PutUint16(ch[6:], n.chainTime)
			buf = append(buf, ch...)
		}
	}
	for _, ev := range events {
		evb := make([]byte, 36)
		le.PutUint16(evb[0:], uint16(ev[0]))
		le.PutUint32(evb[4:], ev[1])
		le.PutUint32(evb[16:], math.Float32bits(150.5))
		buf = append(buf, evb...)
	}
	for _, cp := range cps {
		cb := make([]byte, 16)
		le.PutUint16(cb[0:], uint16(int16(cp[0])))
		le.PutUint16(cb[2:], uint16(int16(cp[1])))
		le.PutUint32(cb[4:], uint32(cp[2]))
		le.PutUint32(cb[8:], uint32(cp[3]))
		le.PutUint32(cb[12:], uint32(cp[4]))
		buf = append(buf, cb...)
	}
	return buf
}

func TestParseRbffV20TypesAndSwitch(t *testing.T) {
	notes := []v20NoteSpec{
		{start: -1400, fly: 2400, color: 1, top: 1, typ: 0, pos: 2},    // normal top
		{start: -400, fly: 2400, color: 0, typ: 1, long: 800, pos: 4},  // long
		{start: 600, fly: 2400, color: 0, typ: 3, pos: 0, flag: 0x10},  // BigBang big left
		{start: 1600, fly: 2400, color: 1, typ: 3, pos: 3, flag: 0x10}, // BigBang small center
		{start: 2600, fly: 2400, color: 1, typ: 4, pos: 5},             // Switch blue lane5
		{start: 3000, fly: 2400, from: 0, fromSet: true, reflect: []int16{1}, typ: 0, pos: 1, flag: 8, chainLast: 0, chainNext: -1, chainSeg: 2, chainTime: 400},
	}
	events := [][2]uint32{{3, 500}}
	cps := [][5]int32{
		{4, 0, 200, 5000, 1}, // time 5200 route 1
		{4, 1, 400, 5200, 2}, // time 5600 route 2
	}
	raw := buildV20Chart(t, notes, events, cps)
	c, err := ParseRbff(raw)
	if err != nil {
		t.Fatalf("ParseRbff v20: %v", err)
	}
	if c.Version != 20 || len(c.Notes) != 6 || len(c.Bpms) != 1 || c.Bpms[0].Time != 500 || len(c.SwitchCP) != 2 {
		t.Fatalf("解析结果异常: ver=%d notes=%d bpms=%+v cps=%+v", c.Version, len(c.Notes), c.Bpms, c.SwitchCP)
	}
	if c.Notes[2].Type != 3 || c.Notes[2].Position != 0 || c.Notes[2].Flags != 0x10 {
		t.Fatalf("BigBang 字段: %+v", c.Notes[2])
	}
	if c.Notes[3].Position != 3 || c.Notes[4].Type != 4 || c.Notes[4].Position != 5 {
		t.Fatalf("BigBang small / Switch 字段: %+v %+v", c.Notes[3], c.Notes[4])
	}
	if c.SwitchCP[0].Time != 5200 || c.SwitchCP[0].Route != 1 || c.SwitchCP[1].Time != 5600 || c.SwitchCP[1].Route != 2 {
		t.Fatalf("SwitchCP=%+v", c.SwitchCP)
	}
	if c.Notes[5].Chain == nil || c.Notes[5].Chain.Last != 0 || c.Notes[5].Chain.Next != 0xffff || c.Notes[5].Chain.Seg != 2 {
		t.Fatalf("chain=%+v", c.Notes[5].Chain)
	}
	ms := ChartToNotes(c, 1)
	if len(ms) != 6 {
		t.Fatalf("notes=%d", len(ms))
	}
	wantKinds := []chart.NoteKind{chart.KindNote, chart.KindLong, chart.KindBigBang, chart.KindBigBang, chart.KindSwitch, chart.KindNote}
	for i, k := range wantKinds {
		if ms[i].Kind != k {
			t.Fatalf("note[%d] kind=%q want %q", i, ms[i].Kind, k)
		}
	}
	if ms[2].Lane != 0 || ms[2].IsTop() || ms[2].IsRandom() {
		t.Fatalf("BigBang big: %+v", ms[2])
	}
	if ms[3].Lane != 3 || ms[3].Side != chart.SideBlue {
		t.Fatalf("BigBang small: %+v", ms[3])
	}
	sw := ms[4]
	if len(sw.SwitchPath) != 2 || sw.SwitchPath[0].Time != 5200 || sw.SwitchPath[0].Route != 1 ||
		sw.SwitchPath[1].Time != 5600 || sw.SwitchPath[1].Route != 2 || sw.GetLongTime() != 600 {
		t.Fatalf("Switch note: %+v", sw)
	}
}

func TestEncodeRbffV20RoundTrip(t *testing.T) {
	fly := 2400.0
	base := chart.EmptyChart(150)
	base.FlyTime = 2400
	base.Notes = []chart.MNote{
		{ID: "n", Side: chart.SideRed, Top: chart.Bool(true), Lane: 2, Time: 1000, Fly: &fly, Kind: chart.KindNote},
		{ID: "l", Side: chart.SideBlue, Lane: 4, Time: 2000, Fly: &fly, Kind: chart.KindLong, LongTime: chart.Num(800)},
		{ID: "bb1", Side: chart.SideRed, Lane: 0, Time: 3000, Fly: &fly, Kind: chart.KindBigBang},
		{ID: "bb2", Side: chart.SideBlue, Lane: 3, Time: 4000, Fly: &fly, Kind: chart.KindBigBang},
		{ID: "sw", Side: chart.SideBlue, Lane: 5, Time: 5000, Fly: &fly, Kind: chart.KindSwitch,
			SwitchPath: []chart.SwitchPoint{{Time: 5350, Route: 1}, {Time: 5700, Route: 3}}},
	}
	base.BpmEvents = []chart.BpmEvent{{Time: 500, Bpm: 150.5}}
	raw, err := EncodeRbff(base, 9000)
	if err != nil {
		t.Fatalf("EncodeRbff v20: %v", err)
	}
	if got := binary.LittleEndian.Uint32(raw[4:]); got != 20 {
		t.Fatalf("version=%d want 20", got)
	}
	c, err := ParseRbff(raw)
	if err != nil {
		t.Fatalf("ParseRbff roundtrip: %v", err)
	}
	if c.Version != 20 || len(c.Notes) != 5 || len(c.SwitchCP) != 2 || len(c.Bpms) != 1 {
		t.Fatalf("roundtrip 结构: %+v", c)
	}
	ms := ChartToNotes(c, 1)
	if ms[2].Kind != chart.KindBigBang || ms[2].Lane != 0 || ms[3].Kind != chart.KindBigBang || ms[3].Lane != 3 || ms[3].Side != chart.SideBlue {
		t.Fatalf("BigBang roundtrip: %+v %+v", ms[2], ms[3])
	}
	sw := ms[4]
	if sw.Kind != chart.KindSwitch || len(sw.SwitchPath) != 2 ||
		sw.SwitchPath[0].Time != 5350 || sw.SwitchPath[0].Route != 1 ||
		sw.SwitchPath[1].Time != 5700 || sw.SwitchPath[1].Route != 3 {
		t.Fatalf("Switch roundtrip: %+v", sw)
	}
	// 带旧版 Slide 的混合谱面无法写进 v20，必须明确报错而不是静默丢数据。
	base.Notes = append(base.Notes, chart.MNote{ID: "sl", Side: chart.SideRed, Lane: 1, Time: 6000, Kind: chart.KindSlide})
	if _, err := EncodeRbff(base, 9000); err == nil {
		t.Fatal("v20 混入 Slide 应报错")
	}
	// Switch 无检查点 / route 越界应报错
	base.Notes = []chart.MNote{{ID: "sw0", Side: chart.SideRed, Lane: 1, Time: 1000, Kind: chart.KindSwitch}}
	if _, err := EncodeRbff(base, 9000); err == nil {
		t.Fatal("无检查点 Switch 应报错")
	}
	base.Notes = []chart.MNote{{ID: "sw4", Side: chart.SideRed, Lane: 1, Time: 1000, Kind: chart.KindSwitch,
		SwitchPath: []chart.SwitchPoint{{Time: 1200, Route: 4}}}}
	if _, err := EncodeRbff(base, 9000); err == nil {
		t.Fatal("Switch route=4 应报错")
	}
}

// TestV20PreservesVoFlagFlagsPhase 回归（2026-12-21 全量语料审计）：
// v20 音符 body+8 的 voFlag、body+12 flags 的低位（0x02/0x04/0x10/0x20）与 body+16 的拍内相位字节
// 以前解析时被丢弃（VoFlag 恒 0、extraFlags 只留 0x10、phase 写 0），导出即改变原谱。
// 现在要求 导入→编辑器模型→导出→再解析 后这三项与原值一致。
func TestV20PreservesVoFlagFlagsPhase(t *testing.T) {
	notes := []v20NoteSpec{
		{start: -400, fly: 2400, color: 0, typ: 0, pos: 3, vo: 2, flag: 0x24, phase: 36}, // VO 普通音（出射 reflect + 0x04 基位）
		{start: 600, fly: 2400, color: 1, typ: 1, long: 800, pos: 4, vo: 2, flag: 0x05, phase: 24},
		{start: 1600, fly: 2400, color: 0, typ: 3, pos: 0, vo: 2, flag: 0x15, phase: 12}, // BigBang + plain + voFlag=2 + 0x04
		{start: 2600, fly: 2400, color: 0, typ: 0, pos: 1, flag: 0x02, phase: 47},        // 只有 0x02 的普通音
	}
	raw := buildV20Chart(t, notes, nil, nil)
	c, err := ParseRbff(raw)
	if err != nil {
		t.Fatalf("ParseRbff v20: %v", err)
	}
	wantPhase := []int{36, 24, 12, 47}
	for i, w := range []int{2, 2, 2, 0} {
		if c.Notes[i].VoFlag != w || c.Notes[i].BeatPhase != wantPhase[i] {
			t.Fatalf("note[%d] vo=%d phase=%d want vo=%d phase=%d", i, c.Notes[i].VoFlag, c.Notes[i].BeatPhase, w, wantPhase[i])
		}
	}
	ms := ChartToNotes(c, 1)
	if !ms[0].IsVo() || !ms[1].IsVo() || !ms[2].IsVo() || ms[3].IsVo() {
		t.Fatalf("Vo 映射异常: %v %v %v %v", ms[0].IsVo(), ms[1].IsVo(), ms[2].IsVo(), ms[3].IsVo())
	}
	if !ms[2].IsPlain() || ms[2].Raw == nil || ms[2].Raw.ExtraFlags&0x14 != 0x14 {
		t.Fatalf("BigBang plain/extraFlags: plain=%v raw=%+v", ms[2].IsPlain(), ms[2].Raw)
	}
	c2 := &chart.ChartData{Version: 20, FlyTime: 2400, Notes: ms}
	raw2, err := EncodeRbff(c2, 6000)
	if err != nil {
		t.Fatalf("EncodeRbff: %v", err)
	}
	back, err := ParseRbff(raw2)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	for i := range notes {
		if back.Notes[i].VoFlag != c.Notes[i].VoFlag || back.Notes[i].Flags != c.Notes[i].Flags || back.Notes[i].BeatPhase != c.Notes[i].BeatPhase {
			t.Fatalf("note[%d] roundtrip vo=%d/%d flags=%#x/%#x phase=%d/%d", i,
				back.Notes[i].VoFlag, c.Notes[i].VoFlag, back.Notes[i].Flags, c.Notes[i].Flags, back.Notes[i].BeatPhase, c.Notes[i].BeatPhase)
		}
	}
}

// TestV20ChainAndRawExtras 回归：
// 1) v20 链（flags 0x08）成员各自带明确 position 时，导入不得把整条链吸到第一颗的轨道上
//    （Giant Strength / Snow Eagle 实测一链跨多轨）；旧版 JS 吸附语义仍由 AssignRandomLanes 保留。
// 2) voFlag=1 的长按（London EVOLVED 2 颗）语义未知，解析后以 NoteRaw.VoRaw 原样保存并回写。
// 3) type=0 的 BPM 事件覆盖谱面头 BPM（Vairocana：头 290、t=0 事件 145）。
func TestV20ChainAndRawExtras(t *testing.T) {
	notes := []v20NoteSpec{
		{start: 0, fly: 1000, color: 0, typ: 0, pos: 2, flag: 0x1c, chainLast: -1, chainNext: 1, chainSeg: 0, chainTime: 300},
		{start: 300, fly: 1000, color: 0, typ: 0, pos: 4, flag: 0x1c, chainLast: 0, chainNext: -1, chainSeg: 1, chainTime: 0},
		{start: 200, fly: 1000, color: 1, typ: 1, long: 500, pos: -1, vo: 1, flag: 0x04, chainLast: -1, chainNext: -1},
	}
	events := [][2]uint32{{3, 0}} // t=0 的 BPM 事件
	raw := buildV20Chart(t, notes, events, nil)
	binary.LittleEndian.PutUint32(raw[16:], math.Float32bits(290))
	evOff := 44 + (14+24+12) + (14+24+12) + (14+24)
	binary.LittleEndian.PutUint32(raw[evOff+16:], math.Float32bits(145))
	c, err := ParseRbff(raw)
	if err != nil {
		t.Fatalf("ParseRbff: %v", err)
	}
	ms := ChartToNotes(c, 1)
	if ms[0].Lane != 2 || ms[1].Lane != 4 {
		t.Fatalf("v20 链轨道被改写: %v %v", ms[0].Lane, ms[1].Lane)
	}
	if ms[2].IsVo() || ms[2].Raw == nil || ms[2].Raw.VoRaw != 1 {
		t.Fatalf("vo=1 保留失败: vo=%v raw=%+v", ms[2].IsVo(), ms[2].Raw)
	}
	tl := chart.BpmEventsFromChart(c.Bpm, []chart.BpmEvent{{Time: 0, Bpm: c.Bpms[0].Bpm}})
	if len(tl) != 1 || tl[0].Time != 0 || tl[0].Bpm != 145 {
		t.Fatalf("t=0 BPM 事件应覆盖谱面头: %+v", tl)
	}
	back, err := ParseRbff(mustEncodeV20(t, ms))
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	// 编码器按命中时间重排：hit 1000(链首 pos2) / 1200(vo=1 长按) / 1300(链尾 pos4)
	if back.Notes[1].VoFlag != 1 || back.Notes[0].Position != 2 || back.Notes[2].Position != 4 {
		t.Fatalf("roundtrip: %+v", back.Notes)
	}
	// 旧版吸附语义不变
	legacy := AssignRandomLanes(ms[:2], 1, [][]string{{ms[0].ID, ms[1].ID}})
	if legacy[0].Lane != 2 || legacy[1].Lane != 2 {
		t.Fatalf("旧版链吸附语义被改: %v %v", legacy[0].Lane, legacy[1].Lane)
	}
}

func mustEncodeV20(t *testing.T, ms []chart.MNote) []byte {
	t.Helper()
	c := chart.EmptyChart(150)
	c.Version = 20
	c.Notes = ms
	c.Chains = [][]string{{ms[0].ID, ms[1].ID}}
	c.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 145}}
	raw, err := EncodeRbff(c, 5000)
	if err != nil {
		t.Fatalf("EncodeRbff: %v", err)
	}
	return raw
}

func TestParseRbffV20RejectsInvalid(t *testing.T) {
	base := []v20NoteSpec{{start: 0, fly: 1000, typ: 0, pos: 0}}
	badBig := []v20NoteSpec{{start: 0, fly: 1000, typ: 3, pos: 2, flag: 0x10}}
	if _, err := ParseRbff(buildV20Chart(t, badBig, nil, nil)); err == nil {
		t.Fatal("BigBang pos=2 应拒绝")
	}
	sw := []v20NoteSpec{{start: 0, fly: 1000, typ: 4, pos: 3}}
	if _, err := ParseRbff(buildV20Chart(t, sw, nil, nil)); err == nil {
		t.Fatal("Switch 无 checkpoint 应拒绝")
	}
	cpBadRoute := [][5]int32{{0, 0, 100, 1100, 4}}
	if _, err := ParseRbff(buildV20Chart(t, sw, nil, cpBadRoute)); err == nil {
		t.Fatal("Switch route=4 应拒绝")
	}
	cpEarly := [][5]int32{{0, 0, 100, 900, 0}}
	if _, err := ParseRbff(buildV20Chart(t, sw, nil, cpEarly)); err == nil {
		t.Fatal("Switch cp time <= parent hit 应拒绝")
	}
	ok := buildV20Chart(t, base, nil, nil)
	if _, err := ParseRbff(append(ok, 0)); err == nil {
		t.Fatal("尾随字节应拒绝")
	}
}
