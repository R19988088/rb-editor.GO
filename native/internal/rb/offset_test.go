package rb

import (
	"bytes"
	"os"
	"testing"

	"rbeditor/internal/chart"
)

func numPtr(v float64) *float64 { return &v }

func TestExportShiftsTimesByChartOffset(t *testing.T) {
	id := 100000101.0
	title := "T"
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	c := chart.EmptyChart(150)
	// 谱面 offset = 978ms：谱面时间 0 对应音频 978ms；官方客户端固定 1500ms 提前量，
	// 因此导出时全部时间要平移 978−1500 = −522ms。
	c.OffsetMS = numPtr(978)
	c.Notes = []chart.MNote{{ID: "a", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote}}
	c.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}, {Time: 5000, Bpm: 180}}
	charts[chart.Hard] = c
	out, err := ExportPackage(ExportOptions{
		Raw:        NewOrderedBytes(),
		Audio:      []byte{9},
		Meta:       ProjectMeta{Info: Info{ID: &id, Title: &title}},
		Charts:     charts,
		Key:        K1,
		DurationMs: 60000,
	})
	if err != nil {
		t.Fatal(err)
	}
	files, err := Unzip(out)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := DecryptEntry(files.M["note_har"], K1)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRbff(plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Notes) != 1 || parsed.Notes[0].HitTime != 478 {
		t.Fatalf("offset=978 应平移 −522ms: %+v", parsed.Notes)
	}
	// 初始 BPM 事件在 0 → −522 会被跳过或夹到 0，主要校验后续事件平移
	found180 := false
	for _, b := range parsed.Bpms {
		if b.Bpm == 180 {
			found180 = true
			if b.Time != 4478 {
				t.Fatalf("BPM 180 应平移至 4478: %+v", b)
			}
		}
	}
	if !found180 {
		t.Fatalf("缺少 BPM 180: %+v", parsed.Bpms)
	}
	// 默认 offset=1500 时保持不变：用 Basic 验证
	basic := chart.EmptyChart(150)
	basic.Notes = []chart.MNote{{ID: "b", Side: chart.SideRed, Lane: 1, Time: 1000, Kind: chart.KindNote}}
	charts[chart.Basic] = basic
	out2, err := ExportPackage(ExportOptions{
		Raw:        NewOrderedBytes(),
		Audio:      []byte{9},
		Meta:       ProjectMeta{Info: Info{ID: &id, Title: &title}},
		Charts:     charts,
		Key:        K1,
		DurationMs: 60000,
	})
	if err != nil {
		t.Fatal(err)
	}
	files2, _ := Unzip(out2)
	plain2, _ := DecryptEntry(files2.M["note_bas"], K1)
	parsed2, err := ParseRbff(plain2)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed2.Notes) != 1 || parsed2.Notes[0].HitTime != 1000 {
		t.Fatalf("默认 offset=1500 不应平移: %+v", parsed2.Notes)
	}
}

// TestExportV20OffsetUsesZeroLead v20（6 代）谱面没有客户端 1500ms 前导：offset=0 不平移，offset=500 平移 +500。
func TestExportV20OffsetUsesZeroLead(t *testing.T) {
	id := 100000101.0
	title := "T"
	build := func(off float64) *RbChart {
		t.Helper()
		charts := map[chart.Difficulty]*chart.ChartData{}
		for _, d := range chart.DIFFS {
			charts[d] = chart.EmptyChart(150)
		}
		c := chart.EmptyChart(150)
		c.Version = 20
		c.OffsetMS = numPtr(off)
		c.Notes = []chart.MNote{{ID: "a", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote}}
		charts[chart.Hard] = c
		out, err := ExportPackage(ExportOptions{
			Raw:        NewOrderedBytes(),
			Audio:      []byte{9},
			Meta:       ProjectMeta{Info: Info{ID: &id, Title: &title, SpecialEntry: "note_har"}},
			Charts:     charts,
			Key:        K1,
			DurationMs: 60000,
		})
		if err != nil {
			t.Fatal(err)
		}
		files, err := Unzip(out)
		if err != nil {
			t.Fatal(err)
		}
		blob, ok := files.Get("note_har")
		if !ok {
			t.Fatalf("缺少 note_har")
		}
		plain, err := DecryptEntry(blob, K1)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseRbff(plain)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	p0 := build(0)
	if len(p0.Notes) != 1 || p0.Notes[0].HitTime != 1000 {
		t.Fatalf("v20 offset=0 不应平移: %+v", p0.Notes)
	}
	p500 := build(500)
	if len(p500.Notes) != 1 || p500.Notes[0].HitTime != 1500 {
		t.Fatalf("v20 offset=500 应平移 +500: %+v", p500.Notes)
	}
}

// TestExtractPreviewReal v20 还原包自带 pre 预览音频；ExtractPreview 只取出这一条。
func TestExtractPreviewReal(t *testing.T) {
	path := `E:\下载\动感弹珠 rb 谱面\悠久还原\7 Colors.rb`
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("样本包不存在: %v", err)
	}
	pre, err := ExtractPreview(data)
	if err != nil {
		t.Fatalf("ExtractPreview: %v", err)
	}
	if len(pre) < 1000 {
		t.Fatalf("pre 数据过短: %d", len(pre))
	}
	if !bytes.Contains(pre[:minInt(len(pre), 32)], []byte("ftyp")) {
		t.Fatalf("pre 不像 M4A/MP4（未找到 ftyp）: % x", pre[:minInt(len(pre), 16)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestProjectFileChartOffsetRoundTrip(t *testing.T) {
	id := 100000101.0
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	// 三个难度分别：未设置（默认 1500）、显式大偏移 99999、负数 -938（不限制范围，均原样保留）
	charts[chart.Basic].OffsetMS = numPtr(99999)
	charts[chart.Medium].OffsetMS = numPtr(-938)
	blob, err := SaveProjectFile(ProjectMeta{Info: Info{ID: &id}}, charts, []byte{7, 7}, nil, NewOrderedBytes(), "K1")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProjectFile(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got := chart.ChartOffset(loaded.Charts[chart.Hard]); got != chart.DefaultOffsetMS {
		t.Fatalf("Hard 缺省 offset got %v want %v", got, chart.DefaultOffsetMS)
	}
	if loaded.Charts[chart.Basic].OffsetMS == nil || *loaded.Charts[chart.Basic].OffsetMS != 99999 {
		t.Fatalf("Basic 显式大偏移 99999 未保留: %+v", loaded.Charts[chart.Basic].OffsetMS)
	}
	if got := chart.ChartOffset(loaded.Charts[chart.Medium]); got != -938 {
		t.Fatalf("Medium offset got %v want -938", got)
	}
}

func TestLegacyOffsetMsAndNoteOffsetMigration(t *testing.T) {
	// 旧工程的 offsetMs（音频毫秒）继续有效。
	c := migrateChart([]byte(`{"notes":[],"bpmEvents":[{"time":0,"bpm":150}],"offsetMs":1777}`))
	if got := chart.ChartOffset(c); got != 1777 {
		t.Fatalf("旧 offsetMs got %v want 1777", got)
	}
	// v2.2 误存的 noteOffset（px）：非默认值按音频 ms 迁回 offsetMs。
	c2 := migrateChart([]byte(`{"notes":[],"bpmEvents":[{"time":0,"bpm":150}],"noteOffset":978}`))
	if got := chart.ChartOffset(c2); got != 978 {
		t.Fatalf("旧 noteOffset=978 应迁为音频 offset 978: %v", got)
	}
	// 默认 62（未真正改过）不迁移，保持默认 1500。
	c3 := migrateChart([]byte(`{"notes":[],"bpmEvents":[{"time":0,"bpm":150}],"noteOffset":62}`))
	if got := chart.ChartOffset(c3); got != chart.DefaultOffsetMS {
		t.Fatalf("默认 noteOffset=62 不应迁移: %v", got)
	}
}
