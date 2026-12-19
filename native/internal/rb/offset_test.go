package rb

import (
	"testing"

	"rbeditor/internal/chart"
)

func numPtr(v float64) *float64 { return &v }

func TestExportShiftsTimesByChartOffset(t *testing.T) {
	id := 100000101.0
	title := "T"
	export := func(off *float64) *RbChart {
		charts := map[chart.Difficulty]*chart.ChartData{}
		for _, d := range chart.DIFFS {
			charts[d] = chart.EmptyChart(150)
		}
		c := chart.EmptyChart(150)
		c.OffsetMS = off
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
		return parsed
	}

	// 默认（未设置 offset = 1500）：导出时间不变
	base := export(nil)
	if len(base.Notes) != 1 || base.Notes[0].HitTime != 1000 {
		t.Fatalf("默认 offset 不应平移: %+v", base.Notes)
	}
	if len(base.Bpms) != 1 || base.Bpms[0].Time != 5000 || base.Bpms[0].Bpm != 180 {
		t.Fatalf("默认 offset BPM 事件: %+v", base.Bpms)
	}
	if base.EndTime < 60000 {
		t.Fatalf("EndTime=%d", base.EndTime)
	}
	// 显式 1500 与默认一致
	same := export(numPtr(1500))
	if len(same.Notes) != 1 || same.Notes[0].HitTime != base.Notes[0].HitTime {
		t.Fatalf("offset=1500 应与默认一致: %+v", same.Notes)
	}

	// offset=1700：整体 +200ms（音符、BPM 事件）
	shifted := export(numPtr(1700))
	if len(shifted.Notes) != 1 || shifted.Notes[0].HitTime != 1200 {
		t.Fatalf("offset=1700 音符应 +200ms: %+v", shifted.Notes)
	}
	if len(shifted.Bpms) != 2 || shifted.Bpms[0].Time != 200 || shifted.Bpms[0].Bpm != 150 ||
		shifted.Bpms[1].Time != 5200 || shifted.Bpms[1].Bpm != 180 {
		t.Fatalf("offset=1700 BPM 事件应 +200ms: %+v", shifted.Bpms)
	}

	// offset=1000：整体 −500ms
	back := export(numPtr(1000))
	if len(back.Notes) != 1 || back.Notes[0].HitTime != 500 {
		t.Fatalf("offset=1000 音符应 −500ms: %+v", back.Notes)
	}
	if len(back.Bpms) != 1 || back.Bpms[0].Time != 4500 {
		t.Fatalf("offset=1000 BPM 事件应 −500ms: %+v", back.Bpms)
	}
}

func TestProjectFileOffsetRoundTrip(t *testing.T) {
	id := 100000101.0
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	// 三个难度分别：未设置（默认 1500）、显式 0（合法值，不能被当成未设置）、1777
	charts[chart.Basic].OffsetMS = numPtr(0)
	charts[chart.Medium].OffsetMS = numPtr(1777)
	blob, err := SaveProjectFile(ProjectMeta{Info: Info{ID: &id}}, charts, []byte{7, 7}, nil, NewOrderedBytes(), "K1")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProjectFile(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got := chart.ChartOffset(loaded.Charts[chart.Hard]); got != 1500 {
		t.Fatalf("Hard 缺省 offset got %v want 1500", got)
	}
	if loaded.Charts[chart.Basic].OffsetMS == nil || *loaded.Charts[chart.Basic].OffsetMS != 0 {
		t.Fatalf("Basic 显式 0 未保留: %+v", loaded.Charts[chart.Basic].OffsetMS)
	}
	if got := chart.ChartOffset(loaded.Charts[chart.Medium]); got != 1777 {
		t.Fatalf("Medium offset got %v want 1777", got)
	}
}
