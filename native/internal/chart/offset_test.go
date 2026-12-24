package chart

import (
	"math"
	"testing"
)

func TestChartOffsetDefaultClampAndRead(t *testing.T) {
	if got := ChartOffset(nil); got != DefaultOffsetMS {
		t.Fatalf("nil ChartData offset got %v want %v", got, DefaultOffsetMS)
	}
	c := &ChartData{}
	if got := ChartOffset(c); got != DefaultOffsetMS {
		t.Fatalf("未设置 offset got %v want %v", got, DefaultOffsetMS)
	}
	v := 978.0
	c.OffsetMS = &v
	if got := ChartOffset(c); got != 978 {
		t.Fatalf("offset got %v want 978", got)
	}
	nan := math.NaN()
	c.OffsetMS = &nan
	if got := ChartOffset(c); got != DefaultOffsetMS {
		t.Fatalf("NaN offset got %v want default %v", got, DefaultOffsetMS)
	}
	// 不设上下限（包括负值、超大值），仅取整到 1ms。
	if ClampOffset(-10) != -10 || ClampOffset(1000000) != 1000000 || ClampOffset(123.6) != 124 {
		t.Fatalf("ClampOffset 不应限制范围: %v %v %v", ClampOffset(-10), ClampOffset(1000000), ClampOffset(123.6))
	}
	if ClampOffset(math.NaN()) != DefaultOffsetMS {
		t.Fatalf("ClampOffset(NaN) got %v want default", ClampOffset(math.NaN()))
	}
}

func TestShiftChartMovesAllTimes(t *testing.T) {
	to := 2500.0
	slide := SlidePoint{Time: 1200, Lane: 2}
	c := &ChartData{
		Notes: []MNote{{
			ID: "n1", Time: 1000,
			SlideTo:    &SlidePoint{Time: 1300, Lane: 1},
			SlidePath:  []SlidePoint{{Time: 1100, Lane: 1}, slide},
			SwitchPath: []SwitchPoint{{Time: 1200, Route: 1}},
		}},
		BpmEvents: []BpmEvent{{Time: 0, Bpm: 150}, {Time: 5000, Bpm: 180}},
		OffsetMS:  &to,
	}
	out := ShiftChart(c, -522)
	if out == c {
		t.Fatal("delta != 0 应返回副本")
	}
	if out.Notes[0].Time != 478 || out.Notes[0].SlideTo.Time != 778 || out.Notes[0].SlidePath[1].Time != 678 || out.Notes[0].SwitchPath[0].Time != 678 {
		t.Fatalf("音符/滑动/检查点时间未平移: %+v", out.Notes[0])
	}
	if out.BpmEvents[0].Time != -522 || out.BpmEvents[1].Time != 4478 {
		t.Fatalf("BPM 未平移: %+v", out.BpmEvents)
	}
	// 不改原谱面
	if c.Notes[0].Time != 1000 || c.Notes[0].SlideTo.Time != 1300 || c.BpmEvents[1].Time != 5000 {
		t.Fatalf("原谱面被改动: %+v %+v", c.Notes[0], c.BpmEvents)
	}
	if ShiftChart(c, 0) != c {
		t.Fatal("delta=0 应原样返回")
	}
}