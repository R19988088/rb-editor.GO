package rb

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"rbeditor/internal/chart"
)

// makeRbffLegacy 合成一份版本 7 的谱面：32 字节头 + 40 字节定长音符记录。
func makeRbffLegacy(bpm float32, endTime int, notes []RbffLegacyNote) []byte {
	buf := make([]byte, RbffLegacyHeaderSize+len(notes)*RbffLegacyNoteStride)
	copy(buf, "RBFF")
	le := binary.LittleEndian
	le.PutUint32(buf[4:], 7)
	le.PutUint32(buf[16:], math.Float32bits(bpm))
	le.PutUint32(buf[20:], uint32(len(notes)))
	le.PutUint32(buf[24:], uint32(int32(endTime)))
	for i, n := range notes {
		off := RbffLegacyHeaderSize + i*RbffLegacyNoteStride
		le.PutUint32(buf[off:], uint32(int32(n.StartTime)))
		le.PutUint32(buf[off+4:], uint32(int32(n.FlyTime)))
		le.PutUint16(buf[off+8:], uint16(n.Number))
		le.PutUint16(buf[off+10:], uint16(int16(n.LinkStart)))
		buf[off+12] = byte(n.Kind)
		buf[off+13] = byte(len(n.Reflect))
		for r, v := range n.Reflect {
			if r >= 8 {
				break
			}
			le.PutUint16(buf[off+14+2*r:], uint16(v))
		}
		for r := len(n.Reflect); r < 8; r++ {
			le.PutUint16(buf[off+14+2*r:], 0xffff)
		}
		buf[off+30] = byte(n.Side)
		buf[off+31] = byte(n.Type)
		buf[off+32] = byte(n.Hold)
	}
	return buf
}

// RbffLegacyNote 是 makeRbffLegacy 的输入。
type RbffLegacyNote struct {
	StartTime int
	FlyTime   int
	Number    int
	LinkStart int
	Kind      int
	Reflect   []int
	Side      int
	Type      int
	Hold      int
}

func TestParseRbffLegacyLayout(t *testing.T) {
	blob := makeRbffLegacy(150, 60000, []RbffLegacyNote{
		{StartTime: -400, FlyTime: 2000, Number: 0, LinkStart: -1, Kind: 0, Reflect: []int{1, 3}, Side: 0},
		{StartTime: 1600, FlyTime: 1400, Number: 1, LinkStart: 0, Kind: 1, Reflect: nil, Side: 1},
	})
	c, err := ParseRbff(blob)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if c.Version != 7 {
		t.Fatalf("version=%d", c.Version)
	}
	if c.Bpm != 150 {
		t.Fatalf("bpm=%v", c.Bpm)
	}
	if c.EndTime != 60000 {
		t.Fatalf("endTime=%d", c.EndTime)
	}
	if len(c.Notes) != 2 {
		t.Fatalf("notes=%d", len(c.Notes))
	}
	n0 := c.Notes[0]
	if n0.StartTime != -400 || n0.FlyTime != 2000 || n0.HitTime != 1600 {
		t.Fatalf("时间字段不对: %+v", n0)
	}
	if n0.Number != 0 || n0.Color != 0 || n0.Position != 0xffff || n0.FromNote != 0xffff {
		t.Fatalf("字段不对: %+v", n0)
	}
	if len(n0.Reflect) != 2 || n0.Reflect[0] != 1 || n0.Reflect[1] != 3 {
		t.Fatalf("reflect=%v", n0.Reflect)
	}
	n1 := c.Notes[1]
	if n1.Color != 1 || n1.FromNote != 0 || n1.HitTime != 3000 {
		t.Fatalf("第二条不对: %+v", n1)
	}
}

// TestParseRbffLegacyTruncated 记录截断时不能越界读。
func TestParseRbffLegacyTruncated(t *testing.T) {
	blob := makeRbffLegacy(150, 1000, []RbffLegacyNote{{StartTime: 0, FlyTime: 100, Number: 0, LinkStart: -1}})
	if _, err := ParseRbff(blob[:len(blob)-8]); err == nil {
		t.Fatal("截断应当报错")
	}
}

// TestLegacyNoteToEditor 校验旧格式转成编辑器模型后走随机轨道（网页版对 version<=11 的处理）。
func TestLegacyNoteToEditor(t *testing.T) {
	blob := makeRbffLegacy(150, 5000, []RbffLegacyNote{
		{StartTime: 0, FlyTime: 1000, Number: 0, LinkStart: -1, Side: 0},
		{StartTime: 400, FlyTime: 1000, Number: 1, LinkStart: -1, Side: 1},
		{StartTime: 800, FlyTime: 1000, Number: 2, LinkStart: -1, Side: 0},
	})
	c, err := ParseRbff(blob)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	notes := ChartToNotes(c, 0)
	if len(notes) != 3 {
		t.Fatalf("notes=%d", len(notes))
	}
	for i, n := range notes {
		if !n.IsRandom() {
			t.Fatalf("第 %d 条应当标记为随机轨道", i)
		}
		if n.Kind != chart.KindNote {
			t.Fatalf("第 %d 条种类=%v", i, n.Kind)
		}
	}
	if notes[0].Time != 1000 || notes[1].Time != 1400 || notes[2].Time != 1800 {
		t.Fatalf("命中时间不对: %v %v %v", notes[0].Time, notes[1].Time, notes[2].Time)
	}
	if notes[0].Side != chart.SideRed || notes[1].Side != chart.SideBlue {
		t.Fatalf("颜色映射不对: %v %v", notes[0].Side, notes[1].Side)
	}
}

// TestLegacyRealPackage 用真实初代谱包校验（设置 RB_V7_SAMPLE 才会跑）。
func TestLegacyRealPackage(t *testing.T) {
	p := os.Getenv("RB_V7_SAMPLE")
	if p == "" {
		t.Skip("未设置 RB_V7_SAMPLE")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Skip("读取失败:", err)
	}
	pkg, err := LoadRbPackage(data)
	if err != nil {
		t.Fatalf("解包失败: %v", err)
	}
	for _, d := range []chart.Difficulty{chart.Basic, chart.Medium, chart.Hard} {
		c := pkg.Charts[d]
		if c == nil || len(c.Notes) == 0 {
			t.Fatalf("%s 没有解析出音符", d)
		}
		t.Logf("%s: version=%d notes=%d endTime=%d", d, c.Version, len(c.Notes), c.EndTime)
	}
}