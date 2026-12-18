package chart

import (
	"math"
	"testing"
)

func TestMeterModel(t *testing.T) {
	// 默认 4/4
	if n, d := MeterAt(nil, 1); n != 4 || d != 4 {
		t.Fatalf("default meter=%d/%d", n, d)
	}
	if !near(BeatsPerBar(4, 4), 4, 1e-9) || !near(BeatsPerBar(5, 4), 5, 1e-9) ||
		!near(BeatsPerBar(6, 8), 3, 1e-9) || !near(BeatsPerBar(1, 6), 2.0/3.0, 1e-9) {
		t.Fatal("BeatsPerBar mismatch")
	}
	ms := SetMeter(nil, 3, 5, 4)
	if len(ms) != 1 || ms[0] != (MeterEvent{Bar: 3, Num: 5, Den: 4}) {
		t.Fatalf("SetMeter=%+v", ms)
	}
	if n, d := MeterAt(ms, 2); n != 4 || d != 4 {
		t.Fatalf("before segment %d/%d", n, d)
	}
	if n, d := MeterAt(ms, 3); n != 5 || d != 4 {
		t.Fatalf("at segment %d/%d", n, d)
	}
	// 紧接着设置相同拍号 → 冗余项被清理
	ms = SetMeter(ms, 7, 5, 4)
	if len(ms) != 1 {
		t.Fatalf("redundant meter kept: %+v", ms)
	}
	// 改回 4/4 → 事件被清理
	ms = SetMeter(ms, 3, 4, 4)
	if len(ms) != 0 {
		t.Fatalf("revert 4/4 not cleaned: %+v", ms)
	}
	// 1/6 分段
	ms = SetMeter(nil, 4, 1, 6)
	if n, d := MeterAt(ms, 4); n != 1 || d != 6 {
		t.Fatalf("1/6 seg=%d/%d", n, d)
	}
	// 第一小节设 4/4 → 不产生事件
	if ms2 := SetMeter(nil, 1, 4, 4); len(ms2) != 0 {
		t.Fatalf("bar1 4/4 should be empty: %+v", ms2)
	}
}

func TestBarAtMeters(t *testing.T) {
	// 120 BPM：1 拍 = 500ms
	ev := []BpmEvent{{0, 120}}
	ms := []MeterEvent{{Bar: 2, Num: 5, Den: 4}}
	// 小节：1 = [0,2000) 4/4；2 = [2000,4500) 5/4；3 = [4500,7000)
	cases := []struct {
		time float64
		bar  int
	}{
		{0, 1}, {1999, 1}, {2000, 2}, {4499, 2}, {4500, 3}, {6999, 3}, {7000, 4},
	}
	for _, c := range cases {
		if got := BarAtMeters(ev, ms, c.time); got != c.bar {
			t.Errorf("BarAtMeters(%v)=%d want %d", c.time, got, c.bar)
		}
	}
	if !near(BarStartTime(ev, ms, 1), 0, 1e-6) || !near(BarStartTime(ev, ms, 2), 2000, 1e-6) ||
		!near(BarStartTime(ev, ms, 3), 4500, 1e-6) || !near(BarStartTime(ev, ms, 4), 7000, 1e-6) {
		t.Fatal("BarStartTime mismatch")
	}
	// 1/6：每小节 2/3 拍 → 120 BPM 下 333.33ms
	ms2 := []MeterEvent{{Bar: 2, Num: 1, Den: 6}}
	if !near(BarStartTime(ev, ms2, 2), 2000, 1e-6) || !near(BarStartTime(ev, ms2, 3), 2000+1000.0/3.0, 1e-6) {
		t.Fatalf("1/6 bar start=%v", BarStartTime(ev, ms2, 3))
	}
}

func TestBuildGridMeters(t *testing.T) {
	base := GridOptions{
		Events:  []BpmEvent{{0, 120}},
		Quant:   16,
		Zoom:    1,
		JudgeY:  0,
		PxPerMs: 76.0 / 500,
		EndTime: 20000,
		From:    0,
		To:      9000,
		Meters:  []MeterEvent{{Bar: 2, Num: 5, Den: 4}},
	}
	res := BuildGrid(base)
	wantBars := []float64{0, 2000, 4500, 7000}
	if len(res.Bars) < 4 {
		t.Fatalf("bars=%+v", res.Bars)
	}
	for i, wt := range wantBars {
		if res.Bars[i].Num != i+1 {
			t.Fatalf("bar #%d num=%d", i, res.Bars[i].Num)
		}
		if !near(-res.Bars[i].Y/(76.0/500), wt, 1e-3) {
			t.Fatalf("bar %d time=%v want %v", i+1, -res.Bars[i].Y/(76.0/500), wt)
		}
	}
	// 小节线必须出现在 Lines 里（Kind=bar）
	barYs := map[int]int{}
	for _, l := range res.Lines {
		if l.Kind == "bar" {
			barYs[int(jsRound(l.Y*1000))] = 1
		}
	}
	for _, b := range res.Bars {
		if barYs[int(jsRound(b.Y*1000))] == 0 {
			t.Fatalf("bar y=%v missing from lines", b.Y)
		}
	}
	// 关闭拍号时与旧行为相同
	off := base
	off.Meters = nil
	r0 := BuildGrid(off)
	var nums []int
	for _, b := range r0.Bars {
		nums = append(nums, b.Num)
	}
	if len(nums) < 4 || nums[0] != 1 || nums[1] != 2 || nums[2] != 3 {
		t.Fatalf("4/4 bars=%v", nums)
	}

	// 1/6 小节：非格点倍数的拍也能生成小节线
	off.Meters = []MeterEvent{{Bar: 2, Num: 1, Den: 6}}
	off.Quant = 16
	r1 := BuildGrid(off)
	if len(r1.Bars) < 3 || !near(-r1.Bars[1].Y/(76.0/500), 2000, 1e-3) ||
		!near(-r1.Bars[2].Y/(76.0/500), 2000+1000.0/3.0, 1e-3) {
		t.Fatalf("1/6 bars=%+v", r1.Bars)
	}
}

func TestStretchBar(t *testing.T) {
	bpms := []BpmEvent{{0, 120}}
	notes := []MNote{
		{ID: "a", Time: 0, Kind: KindNote},
		{ID: "b", Time: 500, Kind: KindNote},
		{ID: "c", Time: 1000, Kind: KindLong, LongTime: Num(1000)},
		{ID: "d", Time: 2000, Kind: KindNote},
		{ID: "e", Time: 3000, Kind: KindNote},
		{ID: "s", Time: 500, Kind: KindSlide, SlidePath: []SlidePoint{{Lane: 1, Time: 250}, {Lane: 2, Time: 1500}}, SlideTo: &SlidePoint{Lane: 3, Time: 4000}},
	}
	// 把第 1 小节（0–2000）拉长到 2500（+25%）
	n2, b2, ok := StretchBar(notes, bpms, nil, 0, 2500)
	if !ok {
		t.Fatal("stretch failed")
	}
	// 原入参不被修改
	if notes[1].Time != 500 || bpms[0].Bpm != 120 {
		t.Fatal("input mutated")
	}
	wantT := map[string]float64{"a": 0, "b": 625, "c": 1250, "d": 2500, "e": 3500, "s": 625}
	for _, n := range n2 {
		if !near(n.Time, wantT[n.ID], 1e-3) {
			t.Errorf("note %s time=%v want %v", n.ID, n.Time, wantT[n.ID])
		}
		if n.ID == "c" && !near(n.GetLongTime(), 1250, 1e-3) {
			t.Errorf("long=%v want 1250", n.GetLongTime())
		}
		if n.ID == "s" {
			if len(n.SlidePath) != 2 || !near(n.SlidePath[0].Time, 312.5, 1e-3) || !near(n.SlidePath[1].Time, 1875, 1e-3) {
				t.Errorf("slidePath=%+v", n.SlidePath)
			}
			if n.SlideTo == nil || !near(n.SlideTo.Time, 4500, 1e-3) {
				t.Errorf("slideTo=%+v", n.SlideTo)
			}
		}
	}
	// BPM：0 → 4*60000/2500=96，2500 恢复 120
	if len(b2) != 2 || !near(b2[0].Time, 0, 1e-6) || !near(b2[0].Bpm, 96, 1e-3) ||
		!near(b2[1].Time, 2500, 1e-6) || !near(b2[1].Bpm, 120, 1e-6) {
		t.Fatalf("bpms=%+v", b2)
	}
	// 网格小节与新时间一致：第 2 小节从 2500 开始
	if got := BarAtMeters(b2, nil, 2500); got != 2 {
		t.Fatalf("bar at 2500=%d", got)
	}
	if got := BarAtMeters(b2, nil, 2499); got != 1 {
		t.Fatalf("bar at 2499=%d", got)
	}
	// 继续拉伸第 2 小节（2500–4500，120 BPM）到 4200：新 BPM=4*60000/1700≈141.176，结束恢复 120，之后平移 -300
	n3, b3, ok := StretchBar(n2, b2, nil, 1, 4200)
	if !ok {
		t.Fatal("second stretch failed")
	}
	// note d 在 2500（第 2 小节起点，不动）；e 3500 → 2500+(1000)*1700/2000=3350；s 的 slideTo 4500（第 2 小节终点）→ 4200
	want3 := map[string]float64{"a": 0, "b": 625, "c": 1250, "d": 2500, "e": 3350, "s": 625}
	for _, n := range n3 {
		if !near(n.Time, want3[n.ID], 1e-3) {
			t.Errorf("2nd note %s time=%v want %v", n.ID, n.Time, want3[n.ID])
		}
		if n.ID == "s" && (n.SlideTo == nil || !near(n.SlideTo.Time, 4200, 1e-3)) {
			t.Errorf("2nd slideTo=%+v want 4200", n.SlideTo)
		}
	}
	if len(b3) != 3 || !near(b3[1].Bpm, 141.176, 1e-3) || !near(b3[2].Time, 4200, 1e-6) || !near(b3[2].Bpm, 120, 1e-6) {
		t.Fatalf("bpms3=%+v", b3)
	}
	// 5/4 小节：1 小节 5 拍；拉长到 3000ms → BPM = 5*60000/3000 = 100
	ms := []MeterEvent{{Bar: 1, Num: 5, Den: 4}}
	_, bM, ok := StretchBar(nil, []BpmEvent{{0, 120}}, ms, 0, 3000)
	if !ok || len(bM) != 2 || !near(bM[0].Bpm, 100, 1e-3) || !near(bM[1].Time, 3000, 1e-6) || !near(bM[1].Bpm, 120, 1e-6) {
		t.Fatalf("5/4 stretch bpms=%+v", bM)
	}
	// 1/6 小节：2/3 拍；默认 120 BPM 时长 333.33ms；拉长 2 倍到 666.67 → BPM = (2/3)*60000/666.67 = 60
	ms2 := []MeterEvent{{Bar: 2, Num: 1, Den: 6}}
	_, bS, ok := StretchBar(nil, []BpmEvent{{0, 120}}, ms2, 1, 2000+2000.0/3.0)
	if !ok || len(bS) != 3 || !near(bS[1].Bpm, 60, 1e-3) {
		t.Fatalf("1/6 stretch bpms=%+v", bS)
	}
	// 非法输入：第 0 条小节线不允许拖
	if _, _, ok := StretchBar(nil, bpms, nil, -1, 1000); ok {
		t.Fatal("barIndex<0 should fail")
	}
	_ = math.Pi
}