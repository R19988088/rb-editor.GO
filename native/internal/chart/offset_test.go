package chart

import "testing"

func TestChartOffsetDefaultClampAndSet(t *testing.T) {
	if got := ChartOffset(nil); got != DefaultOffsetMS {
		t.Fatalf("nil ChartData offset got %v want %v", got, DefaultOffsetMS)
	}
	c := &ChartData{}
	if got := ChartOffset(c); got != DefaultOffsetMS {
		t.Fatalf("未设置 offset got %v want %v", got, DefaultOffsetMS)
	}
	// 显式 0 是合法值（谱面从音频 0ms 开始），不能被当成「未设置」
	zero := 0.0
	c.OffsetMS = &zero
	if got := ChartOffset(c); got != 0 {
		t.Fatalf("offset=0 got %v want 0", got)
	}
	v := 1700.0
	c.OffsetMS = &v
	if got := ChartOffset(c); got != 1700 {
		t.Fatalf("offset=1700 got %v want 1700", got)
	}
	if ClampOffset(-10) != 0 || ClampOffset(MaxOffsetMS+100) != MaxOffsetMS || ClampOffset(1234.6) != 1235 {
		t.Fatalf("ClampOffset 结果不对: %v %v %v", ClampOffset(-10), ClampOffset(MaxOffsetMS+100), ClampOffset(1234.6))
	}
}

func TestShiftChart(t *testing.T) {
	c := &ChartData{
		Notes: []MNote{
			{
				ID: "a", Time: 1000, LongTime: Num(300),
				SlideTo:   &SlidePoint{Lane: 1, Time: 1200},
				SlidePath: []SlidePoint{{Lane: 0, Time: 1000}, {Lane: 1, Time: 1200}},
			},
			{ID: "b", Time: 2000},
		},
		BpmEvents: []BpmEvent{{Time: 0, Bpm: 150}, {Time: 4000, Bpm: 200}},
	}
	if ShiftChart(c, 0) != c {
		t.Fatal("delta=0 应原样返回")
	}
	out := ShiftChart(c, 200)
	if out == c {
		t.Fatal("ShiftChart 应返回副本")
	}
	if out.Notes[0].Time != 1200 || out.Notes[1].Time != 2200 {
		t.Fatalf("音符时间未平移: %+v", out.Notes)
	}
	if out.Notes[0].GetLongTime() != 300 {
		t.Fatalf("长按长度不应平移: %v", out.Notes[0].GetLongTime())
	}
	if out.Notes[0].SlideTo == nil || out.Notes[0].SlideTo.Time != 1400 {
		t.Fatalf("SlideTo 未平移: %+v", out.Notes[0].SlideTo)
	}
	if out.Notes[0].SlidePath[0].Time != 1200 || out.Notes[0].SlidePath[1].Time != 1400 {
		t.Fatalf("SlidePath 未平移: %+v", out.Notes[0].SlidePath)
	}
	if out.BpmEvents[0].Time != 200 || out.BpmEvents[1].Time != 4200 {
		t.Fatalf("BPM 事件未平移: %+v", out.BpmEvents)
	}
	// 原谱面不能被改动
	if c.Notes[0].Time != 1000 || c.Notes[0].SlidePath[0].Time != 1000 || c.Notes[0].SlideTo.Time != 1200 || c.BpmEvents[0].Time != 0 {
		t.Fatalf("原谱面被改动: %+v", c)
	}
}
