package ui

import (
	"math"
	"testing"
)

// v3.57：高分辨率波形包络插值与边界。
func TestWaveformHiEnvelopeAt(t *testing.T) {
	// 2 桶：桶中心 250ms / 750ms
	wf := &waveformHi{
		data:        []float32{-0.2, 0.4, -0.8, 1.0},
		durationMs:  1000,
		buckets:     2,
		msPerBucket: 500,
	}
	mn, mx := wf.envelopeAt(250)
	if math.Abs(float64(mn+0.2)) > 1e-6 || math.Abs(float64(mx-0.4)) > 1e-6 {
		t.Fatalf("桶中心取值错误: %v %v", mn, mx)
	}
	mn, mx = wf.envelopeAt(500)
	if math.Abs(float64(mn+0.5)) > 1e-5 || math.Abs(float64(mx-0.7)) > 1e-5 {
		t.Fatalf("线性插值错误: %v %v want -0.5 0.7", mn, mx)
	}
	if a, b := wf.envelopeAt(-1); a != 0 || b != 0 {
		t.Fatalf("负时间应为静音: %v %v", a, b)
	}
	if a, b := wf.envelopeAt(1001); a != 0 || b != 0 {
		t.Fatalf("超时长应为静音: %v %v", a, b)
	}
	if newWaveformHi(nil) != nil {
		t.Fatal("nil 波形应返回 nil")
	}
}

// v3.57：分块位图逐物理行栅格化——1 物理像素精度、正确的时间行映射与频谱原色（不量化）。
func TestRasterWaveChunkRowsAndColor(t *testing.T) {
	// 1000 桶/秒（1ms/桶）：前 500ms 静音，后 500ms ±0.8
	data := make([]float32, 2000)
	for i := 500; i < 1000; i++ {
		data[2*i] = -0.8
		data[2*i+1] = 0.8
	}
	wf := &waveformHi{data: data, durationMs: 1000, buckets: 1000, msPerBucket: 1}
	w := 100
	h := waveChunkH + 2*waveChunkPad
	rgba := make([]byte, w*h*4)

	// 块 0：[0,384)ms 全静音 → 全透明
	rasterWaveChunk(rgba, w, 0, waveChunkH, 1, wf, nil)
	for i := 3; i < len(rgba); i += 4 {
		if rgba[i] != 0 {
			t.Fatalf("静音块应全透明，像素 %d alpha=%d", i/4, rgba[i])
		}
	}

	// 块 1：[384,768)ms；行 r 中心时间 tc = 770 - (r+0.5)
	rasterWaveChunk(rgba, w, 1, waveChunkH, 1, wf, nil)
	rowPixels := func(r int) []byte { return rgba[r*w*4 : (r+1)*w*4] }
	loudRow := 169 // tc = 600.5ms
	pix := rowPixels(loudRow)
	if pix[0*4+3] != 0 || pix[9*4+3] != 0 {
		t.Fatal("幅度外侧像素不应着色")
	}
	for x := 10; x < 90; x++ {
		p := pix[x*4:]
		if p[0] != 0 || p[1] != 100 || p[2] != 0 || p[3] != 150 {
			t.Fatalf("默认绿色像素异常 x=%d: %v", x, p[:4])
		}
	}
	if pix[90*4+3] != 0 {
		t.Fatal("幅度右侧边界外像素不应着色")
	}
	// tc = 450.5ms 仍在静音段
	silentRow := 319
	for x := 0; x < w; x++ {
		if rowPixels(silentRow)[x*4+3] != 0 {
			t.Fatalf("静音行 %d 像素 %d 不应着色", silentRow, x)
		}
	}
	// 块 2：[768,1152)ms；tc = 1049.5ms 超出音频时长 → 透明
	rasterWaveChunk(rgba, w, 2, waveChunkH, 1, wf, nil)
	rowOut := 104 // tc = 1154 - 104.5 = 1049.5ms
	for x := 0; x < w; x++ {
		if rowPixels(rowOut)[x*4+3] != 0 {
			t.Fatalf("超出音频范围的行不应着色（像素 %d）", x)
		}
	}

	// 频谱色：保留原始 8bit RGB（不做 legacy 的 4bit 量化），alpha=0.5
	spec := &BandAnalysis{Frames: 1, HopSeconds: 1, Color: []int{255, 5, 16}}
	rasterWaveChunk(rgba, w, 1, waveChunkH, 1, wf, spec)
	p := rowPixels(loudRow)[50*4:]
	if p[0] != 255 || p[1] != 5 || p[2] != 16 || p[3] != 128 {
		t.Fatalf("频谱颜色应保持原值 255/5/16/128，得到 %v", p[:4])
	}
}

// v3.57：逐物理行采样（不是按 10ms 桶分块），宽度随包络在行间平滑变化。
func TestRasterWaveChunkRowPrecision(t *testing.T) {
	// 500 桶/秒（2ms/桶）：前 200ms 幅度 0.2，之后 0.8；行时钟 0.25ms。
	data := make([]float32, 500*2)
	for i := 0; i < 500; i++ {
		a := float32(0.2)
		if i >= 100 {
			a = 0.8
		}
		data[2*i] = -a
		data[2*i+1] = a
	}
	wf := &waveformHi{data: data, durationMs: 1000, buckets: 500, msPerBucket: 2}
	w := 200
	h := waveChunkH + 2*waveChunkPad
	rgba := make([]byte, w*h*4)
	// 块 2：[192,288)ms，行时间 tc = 288.5 - (r+0.5)*0.25
	rasterWaveChunk(rgba, w, 2, 96, 0.25, wf, nil)
	rowFor := func(ms float64) int { return int(math.Round((288.5-ms)/0.25 - 0.5)) }
	rowWidth := func(r int) int {
		n := 0
		row := rgba[r*w*4 : (r+1)*w*4]
		for x := 0; x < w; x++ {
			if row[x*4+3] > 0 {
				n++
			}
		}
		return n
	}
	wEarly := rowWidth(rowFor(195))
	wMid := rowWidth(rowFor(200))
	wLate := rowWidth(rowFor(205))
	if wEarly < 38 || wEarly > 42 {
		t.Fatalf("195ms 处宽度=%d want ≈40（幅度 0.2）", wEarly)
	}
	if wLate < 158 || wLate > 162 {
		t.Fatalf("205ms 处宽度=%d want ≈160（幅度 0.8）", wLate)
	}
	if wMid <= wEarly+10 || wMid >= wLate-10 {
		t.Fatalf("200ms 过渡处应逐行插值: early=%d mid=%d late=%d", wEarly, wMid, wLate)
	}
}

// v3.57：分块缓存渲染路径——真实 D2D 渲染不 panic、缓存命中不重建、滚动换块、缩放失效、释放清理。
func TestWaveformHiChunkCacheRender(t *testing.T) {
	a := newFixTestApp(t)
	// 高分辨率波形：20s 全响 ±0.8（0.5ms/桶）
	n := 20 * 1000 * 2
	data := make([]float32, n*2)
	for i := 0; i < n; i++ {
		data[2*i] = -0.8
		data[2*i+1] = 0.8
	}
	a.waveHi = &waveformHi{data: data, durationMs: 20000, buckets: n, msPerBucket: 0.5}
	a.State.Waveform = &Waveform{Duration: 20, Data: []float64{-0.8, 0.8}}
	a.State.AudioMS = 21500
	a.refreshDuration()
	a.State.Now = 1000

	// 真实整窗渲染路径（含 layout / 裁剪 / D2D 绘制）不 panic
	a.Render()
	a.resetWaveCache()

	// 固定几何直接驱动缓存逻辑，保证断言与窗口尺寸/布局无关
	c := newCanvas(a, a.r)
	g := stageGeom{fieldL: 0, fieldR: 1124, fieldT: 0, bodyT: 0, bodyHState: 800, fs: 1}
	ds := c.scale
	if ds <= 0 {
		ds = 1
	}

	type slotSnap struct {
		used bool
		k    int
		name string
	}
	take := func(region int) [waveChunkSlots]slotSnap {
		var out [waveChunkSlots]slotSnap
		for i, s := range a.waveCache.slots[region] {
			out[i] = slotSnap{s.used, s.k, s.name}
		}
		return out
	}
	countUsed := func(snaps [waveChunkSlots]slotSnap) int {
		n := 0
		for _, s := range snaps {
			if s.used {
				n++
			}
		}
		return n
	}

	a.drawWaveRegionCached(c, g, 0, 0, 546)
	wantW := int(math.Round(546 * float64(ds)))
	wantH := waveChunkH + 2*waveChunkPad
	used := 0
	for _, s := range a.waveCache.slots[0] {
		if !s.used {
			continue
		}
		used++
		if s.name == "" || !a.r.HasImage(s.name) {
			t.Fatalf("槽位缺少缓存位图: %+v", s)
		}
		w, h := a.r.ImageSize(s.name)
		if w != wantW || h != wantH {
			t.Fatalf("位图尺寸=%dx%d want %dx%d", w, h, wantW, wantH)
		}
		if s.ver.px != a.pxPerMs() || s.ver.ds != ds || s.ver.wf != a.waveHi {
			t.Fatalf("缓存版本异常: %+v", s.ver)
		}
	}
	if used == 0 || used > waveChunkSlots {
		t.Fatalf("左区使用槽数=%d 异常", used)
	}

	// 中央 84px 列
	a.drawWaveRegionCached(c, g, 1, 42, 126)
	if countUsed(take(1)) == 0 {
		t.Fatal("中央列未生成缓存块")
	}
	if w, _ := a.r.ImageSize(a.waveCache.slots[1][0].name); w != int(math.Round(84*float64(ds))) {
		t.Fatalf("中央列位图宽度=%d want %d", w, int(math.Round(84*float64(ds))))
	}

	// 同一时刻再次绘制：命中缓存，槽位/块号/图像名完全不变
	before0 := take(0)
	a.drawWaveRegionCached(c, g, 0, 0, 546)
	if take(0) != before0 {
		t.Fatalf("同一时刻应复用缓存槽: before=%+v after=%+v", before0, take(0))
	}

	// 播放前进 3s：换入新时间块，槽数仍受上限约束
	a.State.Now = 4000
	a.drawWaveRegionCached(c, g, 0, 0, 546)
	after0 := take(0)
	changed := false
	for i := range after0 {
		if after0[i] != before0[i] {
			changed = true
		}
	}
	if !changed {
		t.Fatalf("进度前进后应换入新的时间块: %+v", after0)
	}
	if countUsed(after0) == 0 || countUsed(after0) > waveChunkSlots {
		t.Fatalf("滚动后槽数=%d 异常", countUsed(after0))
	}
	if old := a.pxPerMs(); old <= 0 {
		t.Fatalf("pxPerMs 异常: %v", old)
	}

	// 缩放变化：px 改变 → 本帧用到的槽位全部按新版本重建（暂时未用到的旧槽位留在原地，待复用时覆盖）
	a.State.Zoom = 2
	a.drawWaveRegionCached(c, g, 0, 0, 546)
	newPx := a.pxPerMs()
	fresh := 0
	for _, s := range a.waveCache.slots[0] {
		if s.used && s.lastUse == a.waveCache.frame {
			fresh++
			if s.ver.px != newPx {
				t.Fatalf("缩放后缓存版本未失效: ver.px=%v now=%v", s.ver.px, newPx)
			}
		}
	}
	if fresh == 0 {
		t.Fatal("缩放后未重建任何缓存块")
	}

	// 释放缓存：位图从渲染器移除，槽位清空
	names := []string{}
	for region := 0; region < 3; region++ {
		for _, s := range a.waveCache.slots[region] {
			if s.used && s.name != "" {
				names = append(names, s.name)
			}
		}
	}
	a.resetWaveCache()
	for _, name := range names {
		if a.r.HasImage(name) {
			t.Fatalf("resetWaveCache 未释放位图 %s", name)
		}
	}
	for region := 0; region < 3; region++ {
		if countUsed(take(region)) != 0 {
			t.Fatalf("resetWaveCache 未清空区域 %d 槽位", region)
		}
	}
}

func BenchmarkRasterWaveChunk(b *testing.B) {
	const w = 682 // 546 设计px × 1.25 缩放
	h := waveChunkH + 2*waveChunkPad
	wf := &waveformHi{data: make([]float32, 2000), durationMs: 10000, buckets: 1000, msPerBucket: 10}
	for i := 0; i < 1000; i++ {
		a := float32(0.9 * math.Abs(math.Sin(float64(i)*0.13)))
		wf.data[2*i] = -a
		wf.data[2*i+1] = a
	}
	spec := &BandAnalysis{Frames: 200, HopSeconds: 0.05, Color: make([]int, 600)}
	for i := range spec.Color {
		spec.Color[i] = (i * 37) & 0xFF
	}
	rgba := make([]byte, w*h*4)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rasterWaveChunk(rgba, w, 1, 2000, 2000/float64(h), wf, spec)
	}
}
