package ui

import (
	"math"

	"rbeditor/internal/audio"
	"rbeditor/internal/render"
)

// waveSpan 描述当前视口内可见的波形桶范围与屏幕映射参数（算法对齐上游 Playfield.tsx drawWave）。
type waveSpan struct {
	bTop    float64
	span    float64
	visTop  float64
	visBot  float64
	buckets int
	h       float32
}

func (a *App) visibleWave(g stageGeom) (waveSpan, bool) {
	wf := a.State.Waveform
	if wf == nil || len(wf.Data) < 2 || wf.Duration <= 0 {
		return waveSpan{}, false
	}
	h := g.bodyHState
	if h <= 0 {
		return waveSpan{}, false
	}
	px := a.pxPerMs()
	if px <= 0 {
		return waveSpan{}, false
	}
	buckets := len(wf.Data) / 2
	durMs := wf.Duration * 1000
	// 波形是音频内容：固定在默认判定线基准（h−62）与固定 1500ms 提前量上，
	// 不随「谱面 offset」（音符区域起点高度）上下移动。
	base := float64(h - 62)
	t := a.State.Now + audio.ClientLeadMS + a.State.Delay
	bTop := ((t + base/px) / durMs) * float64(buckets)
	bBot := ((t + (base-float64(h))/px) / durMs) * float64(buckets)
	span := bTop - bBot
	if span <= 0 {
		return waveSpan{}, false
	}
	visTop := math.Min(bTop, float64(buckets))
	visBot := math.Max(bBot, 0)
	if visTop <= visBot {
		return waveSpan{}, false
	}
	return waveSpan{bTop: bTop, span: span, visTop: visTop, visBot: visBot, buckets: buckets, h: h}, true
}

// bucketColor 返回某个波形桶的颜色：有频谱分析时按时间取频谱色并半透明，否则用默认绿色。
func (a *App) bucketColor(i int, sp waveSpan, wf *Waveform) render.Color {
	if ba := a.State.Spectrum; ba != nil && ba.Frames > 0 && ba.HopSeconds > 0 && len(ba.Color) >= 3 {
		t := float64(i) / float64(sp.buckets) * wf.Duration
		frame := int(math.Round(t / ba.HopSeconds))
		if frame < 0 {
			frame = 0
		}
		if frame >= ba.Frames {
			frame = ba.Frames - 1
		}
		idx := frame * 3
		if idx >= 0 && idx+2 < len(ba.Color) {
			r := quant8(ba.Color[idx])
			g := quant8(ba.Color[idx+1])
			b := quant8(ba.Color[idx+2])
			return render.Color{R: float32(r) / 255, G: float32(g) / 255, B: float32(b) / 255, A: 0.5}
		}
	}
	return render.Color{R: 0, G: 100.0 / 255, B: 0, A: 0.59}
}

// quant8 轻微量化频谱色（4bit/通道），避免整首歌每帧生成大量独立画刷缓存。
func quant8(v int) int {
	if v < 0 {
		v = 0
	}
	if v > 255 {
		v = 255
	}
	return (v & 0xF0) | 8
}

// drawWaveRegion 将可见波形画入区域 [x0,x1]，以区域中心为轴对称展开（幅度 = 半宽）。
// 有高分辨率显示波形（waveHi）时走分块位图缓存路径；否则退回按桶 FillRect 的 legacy 路径。
func (a *App) drawWaveRegion(c *canvas, g stageGeom, region int, x0, x1 float32) {
	if a.waveHi != nil {
		bodyClip := render.Rect{L: x0, T: g.bodyT, R: x1, B: g.bodyT + g.bodyHState}
		c.r.PushClip(bodyClip)
		a.drawWaveRegionCached(c, g, region, x0, x1)
		c.r.PopClip()
		return
	}
	wf := a.State.Waveform
	if wf == nil {
		return
	}
	sp, ok := a.visibleWave(g)
	if !ok {
		return
	}
	half := (x1 - x0) / 2
	if half <= 0 {
		return
	}
	center := x0 + half
	yOf := func(b float64) float32 {
		return g.bodyT + float32((sp.bTop-b)/sp.span*float64(sp.h))
	}
	bodyClip := render.Rect{L: x0, T: g.bodyT, R: x1, B: g.bodyT + g.bodyHState}
	c.r.PushClip(bodyClip)
	i0 := int(math.Floor(sp.visBot))
	i1 := int(math.Ceil(sp.visTop))
	if i0 < 0 {
		i0 = 0
	}
	if i1 > sp.buckets {
		i1 = sp.buckets
	}
	for i := i0; i < i1; i++ {
		mn := wf.Data[2*i]
		mx := wf.Data[2*i+1]
		if mn == 0 && mx == 0 {
			continue
		}
		if mn < -1 {
			mn = -1
		}
		if mx > 1 {
			mx = 1
		}
		if mx < mn {
			mx = mn
		}
		yTop := yOf(float64(i + 1))
		yBot := yOf(float64(i))
		if yBot < g.bodyT || yTop > g.bodyT+g.bodyHState {
			continue
		}
		w := (mx - mn) * float64(half)
		if w < 1 {
			w = 1
		}
		left := float64(center) - mx*float64(half)
		col := a.bucketColor(i, sp, wf)
		c.r.FillRect(render.Rect{
			L: float32(left), T: yTop, R: float32(left) + float32(w), B: yBot,
		}, col)
	}
	c.r.PopClip()
}

// drawWaveSides 把音频波形/频谱曲线扩展到左右两侧整个谱面区域（排除中央 84px AUDIO 列），
// 以各自半区中心为轴，幅度覆盖半区半宽。
func (a *App) drawWaveSides(c *canvas, g stageGeom) {
	if a.State.Waveform == nil || len(a.State.Waveform.Data) < 2 {
		return
	}
	// 左半区：field 左边 → AUDIO 列左缘；右半区：AUDIO 列右缘 → field 右边。
	leftL := g.fieldL
	leftR := g.fieldL + 546
	rightL := g.fieldL + 630
	rightR := g.fieldR
	a.drawWaveRegion(c, g, 0, leftL, leftR)
	a.drawWaveRegion(c, g, 2, rightL, rightR)
}

// drawWaveCenter 在中央 AUDIO 列内绘制原始窄幅波形（上游 84px 列）。
// 调用方已把裁剪区设为 inner。
func (a *App) drawWaveCenter(c *canvas, g stageGeom, inner render.Rect) {
	if a.State.Waveform == nil || len(a.State.Waveform.Data) < 2 {
		return
	}
	if inner.R <= inner.L {
		return
	}
	center := inner.L + (inner.R-inner.L)/2
	if a.waveHi != nil {
		// 高分辨率缓存路径：84px 列，以列中心为轴、半宽 42。
		c.r.PushClip(inner)
		a.drawWaveRegionCached(c, g, 1, center-42, center+42)
		c.r.PopClip()
		return
	}
	// 用一个临时 region 绘制，裁剪到 inner（而不是把边框也盖住）。
	wf := a.State.Waveform
	sp, ok := a.visibleWave(g)
	if !ok {
		return
	}
	half := float32(42)
	yOf := func(b float64) float32 {
		return g.bodyT + float32((sp.bTop-b)/sp.span*float64(sp.h))
	}
	c.r.PushClip(inner)
	i0 := int(math.Floor(sp.visBot))
	i1 := int(math.Ceil(sp.visTop))
	if i0 < 0 {
		i0 = 0
	}
	if i1 > sp.buckets {
		i1 = sp.buckets
	}
	for i := i0; i < i1; i++ {
		mn := wf.Data[2*i]
		mx := wf.Data[2*i+1]
		if mn == 0 && mx == 0 {
			continue
		}
		if mn < -1 {
			mn = -1
		}
		if mx > 1 {
			mx = 1
		}
		if mx < mn {
			mx = mn
		}
		yTop := yOf(float64(i + 1))
		yBot := yOf(float64(i))
		w := (mx - mn) * float64(half)
		if w < 1 {
			w = 1
		}
		left := float64(center) - mx*float64(half)
		col := a.bucketColor(i, sp, wf)
		c.r.FillRect(render.Rect{
			L: float32(left), T: yTop, R: float32(left) + float32(w), B: yBot,
		}, col)
	}
	c.r.PopClip()
}
