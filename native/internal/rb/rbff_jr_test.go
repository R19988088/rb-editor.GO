package rb

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestRbffSideObjectFlagRoundTrip 官方 .rb 的金球用 flags bit 0x20（side_object / has path）
// 编码（APK y1.AbstractC1175y0：isJustReflec = pointCount>0 || flags&0x20）。
// 导入后成为 Links.From（编辑器/演示据此画金球并当 JustReflec 处理），导出时 0x20 不能丢。
func TestRbffSideObjectFlagRoundTrip(t *testing.T) {
	src := &RbChart{
		Version: 14,
		Notes: []RbNote{
			{Number: 0, StartTime: 0, FlyTime: 2400, HitTime: 2400, Position: 2, Flags: 0x14 | 0x20, Reflect: []int{1}},
			{Number: 1, StartTime: 0, FlyTime: 2400, HitTime: 4800, Position: 4, Flags: 0x14},
			{Number: 2, StartTime: 0, FlyTime: 2400, HitTime: 7200, Position: 3, Flags: 0x14},
		},
	}
	links := ChartLinks(src)
	if len(links) != 1 || links[0].From != "n0" || links[0].To != "n1" {
		t.Fatalf("0x20 side_object 应转成 Links.From：%+v", links)
	}
	// ChartToNotes 保持与上游 TS 解码一致（不额外写 isJustReflec）；演示侧用 Links.From 判金球。
	notes := ChartToNotes(src, 1)
	if notes[0].IsJustReflec() {
		t.Fatalf("ChartToNotes 不应改动 isJustReflec（保持 oracle 一致）")
	}

	// 导出：显式 isJustReflec（无 links）也要写 0x20。
	c := &chart.ChartData{
		Notes: []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "jr"; n.Lane = 2; n.Time = 1500; n.JustReflec = chart.Bool(true) }),
			note(func(n *chart.MNote) { n.ID = "pl"; n.Lane = 4; n.Time = 2500 }),
		},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Version:   13,
		FlyTime:   2400,
	}
	raw, err := EncodeRbff(c, 5000)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseRbff(raw)
	if err != nil {
		t.Fatal(err)
	}
	if back.Notes[0].Flags&0x20 == 0 {
		t.Fatalf("JustReflec 未写 0x20: flags=%#x", back.Notes[0].Flags)
	}
	if back.Notes[1].Flags&0x20 != 0 {
		t.Fatalf("普通音符不应带 0x20: flags=%#x", back.Notes[1].Flags)
	}
}

