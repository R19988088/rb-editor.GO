package rb

import (
	"testing"

	"rbeditor/internal/chart"
)

func numPtr(v float64) *float64 { return &v }

func TestExportKeepsTimesWhenNoteOffsetSet(t *testing.T) {
	id := 100000101.0
	title := "T"
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	c := chart.EmptyChart(150)
	// 音符区域起点高度是纯编辑器布局参数，不能改变导出 .rb 的时间。
	c.NoteOffset = numPtr(177)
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
	if len(parsed.Notes) != 1 || parsed.Notes[0].HitTime != 1000 {
		t.Fatalf("NoteOffset 不应平移音符时间: %+v", parsed.Notes)
	}
	if len(parsed.Bpms) != 1 || parsed.Bpms[0].Time != 5000 || parsed.Bpms[0].Bpm != 180 {
		t.Fatalf("NoteOffset 不应平移 BPM 事件: %+v", parsed.Bpms)
	}
	if parsed.EndTime < 60000 {
		t.Fatalf("EndTime=%d", parsed.EndTime)
	}
}

func TestProjectFileNoteOffsetRoundTrip(t *testing.T) {
	id := 100000101.0
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	// 三个难度分别：未设置（默认 62）、显式下限 24、177
	charts[chart.Basic].NoteOffset = numPtr(24)
	charts[chart.Medium].NoteOffset = numPtr(177)
	blob, err := SaveProjectFile(ProjectMeta{Info: Info{ID: &id}}, charts, []byte{7, 7}, nil, NewOrderedBytes(), "K1")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProjectFile(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got := chart.NoteOffsetOf(loaded.Charts[chart.Hard]); got != chart.DefaultNoteOffset {
		t.Fatalf("Hard 缺省 noteOffset got %v want %v", got, chart.DefaultNoteOffset)
	}
	if loaded.Charts[chart.Basic].NoteOffset == nil || *loaded.Charts[chart.Basic].NoteOffset != 24 {
		t.Fatalf("Basic 显式 24 未保留: %+v", loaded.Charts[chart.Basic].NoteOffset)
	}
	if got := chart.NoteOffsetOf(loaded.Charts[chart.Medium]); got != 177 {
		t.Fatalf("Medium noteOffset got %v want 177", got)
	}
}

func TestLegacyOffsetMsIgnoredOnProjectMigration(t *testing.T) {
	// 旧工程的 offsetMs（音频毫秒）不是音符区域起点：读入时忽略，回到默认 62，不能把 1777 当 px。
	old := []byte(`{"notes":[],"bpmEvents":[{"time":0,"bpm":150}],"offsetMs":1777}`)
	c := migrateChart(old)
	if c.NoteOffset != nil {
		t.Fatalf("旧 offsetMs 不应迁成 noteOffset: %+v", *c.NoteOffset)
	}
	if got := chart.NoteOffsetOf(c); got != chart.DefaultNoteOffset {
		t.Fatalf("旧工程 noteOffset got %v want %v", got, chart.DefaultNoteOffset)
	}
}
