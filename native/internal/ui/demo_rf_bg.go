package ui

import (
	"math"

	"rbeditor/internal/render"
)

// v3.29：悠久（6 代）动态背景。
//
// 6 代官方场地底图 gmbg_00.png（386×616 星空）在街机端不是静止贴图：
// 对局中整体缓慢漂移/缩放，并叠加流动的星云光带与闪烁星点。这里用确定性伪随机
// （固定种子 LCG）生成星点，以 demo.animT 为唯一时间源，暂停时自动冻结；
// 全部加法发光，不改变场地/轨道/音符既有布局。

type demoRFStar struct {
	x, y  float32 // 0..1 相对场地
	phase float32
	speed float32
	size  float32
	tint  int // 0 冷白 1 蓝 2 金
	big   bool
}

var demoRFStars = func() []demoRFStar {
	const n = 46
	out := make([]demoRFStar, n)
	s := uint32(0x9E3779B9)
	next := func() float32 {
		s = s*1664525 + 1013904223
		return float32((s>>8)&0xFFFFFF) / float32(0x1000000)
	}
	for i := 0; i < n; i++ {
		st := demoRFStar{
			x:     next(),
			y:     next(),
			phase: next() * 6.2831853,
			speed: 0.45 + next()*1.55,
			size:  0.7 + next()*1.5,
			tint:  int(next() * 3),
		}
		if next() < 0.14 {
			st.big = true
			st.size *= 1.8
		}
		out[i] = st
	}
	return out
}()

// drawDemoRFAnimatedBackground 在 box 内绘制 6 代动态星空背景。
// 调用前场地 box 裁剪已由 drawDemoCourt 压栈。
func (a *App) drawDemoRFAnimatedBackground(c *canvas, box render.Rect, t float64) bool {
	if c == nil || c.r == nil || !c.r.HasImage("rf/gmbg_00") {
		return false
	}
	iw, ih := c.r.ImageSize("rf/gmbg_00")
	bw, bh := box.R-box.L, box.B-box.T
	if iw <= 0 || ih <= 0 || bw <= 0 || bh <= 0 {
		return false
	}
	// 1) 底图：cover + 缓慢呼吸缩放 + 水平/垂直漂移（始终盖满 box，不露边）
	baseSc := math.Max(float64(bw)/float64(iw), float64(bh)/float64(ih))
	zoom := 1.12 + 0.024*math.Sin(t*0.32)
	dw, dh := float32(float64(iw)*baseSc*zoom), float32(float64(ih)*baseSc*zoom)
	px := float32(math.Sin(t*0.37))*bw*0.026 + float32(math.Sin(t*0.13+1.1))*bw*0.010
	py := float32(math.Cos(t*0.29)) * bh * 0.022
	cx, cy := (box.L+box.R)/2+px, (box.T+box.B)/2+py
	c.r.DrawImage("rf/gmbg_00", render.Rect{L: cx - dw/2, T: cy - dh/2, R: cx + dw/2, B: cy + dh/2})

	// 轻微压暗，保证轨道与音符对比度
	c.r.FillRect(box, rgba(0, 0, 0, 0.14))

	c.r.SetAdditive(true)

	// 2) 缓慢游走的星云光团（蓝紫 + 青金）
	x1 := (box.L+box.R)/2 + float32(math.Sin(t*0.19))*bw*0.22
	y1 := box.T + bh*(0.30+0.10*float32(math.Cos(t*0.23)))
	r1 := bw * 0.58
	c.r.FillEllipseRadialGradient(x1, y1, r1, r1*1.15, x1, y1, r1,
		render.Stop{Pos: 0, Color: rgba(72, 96, 255, 0.13)},
		render.Stop{Pos: 0.55, Color: rgba(90, 60, 210, 0.055)},
		render.Stop{Pos: 1, Color: rgba(40, 20, 120, 0)})
	x2 := (box.L+box.R)/2 + float32(math.Cos(t*0.16+0.8))*bw*0.24
	y2 := box.T + bh*(0.72+0.08*float32(math.Sin(t*0.21)))
	r2 := bw * 0.50
	c.r.FillEllipseRadialGradient(x2, y2, r2, r2*1.1, x2, y2, r2,
		render.Stop{Pos: 0, Color: rgba(50, 190, 255, 0.075)},
		render.Stop{Pos: 0.6, Color: rgba(40, 120, 220, 0.035)},
		render.Stop{Pos: 1, Color: rgba(0, 60, 160, 0)})

	// 3) 斜向流动的极光带（两条，缓慢横扫）
	for k := 0; k < 2; k++ {
		ph := t*0.055 + float64(k)*0.5
		prog := float32(ph - math.Floor(ph)) // 0..1
		bandW := bw * 0.20
		bx := box.L - bandW + (bw+bandW*2)*prog
		deg := float32(-18 + 6*k)
		c.pushRotate((box.L+box.R)/2, (box.T+box.B)/2, deg)
		dx := bx - (box.L+box.R)/2
		alpha := 0.055 + 0.02*float32(math.Sin(t*0.6+float64(k)*2))
		col := [3]float32{110, 170, 255}
		if k == 1 {
			col = [3]float32{255, 190, 110}
			alpha *= 0.7
		}
		r := render.Rect{L: dx - bandW/2, T: -bh, R: dx + bandW/2, B: bh}
		c.r.FillLinearGradient(r, r.L, 0, r.R, 0,
			render.Stop{Pos: 0, Color: rgba(col[0], col[1], col[2], 0)},
			render.Stop{Pos: 0.45, Color: rgba(col[0], col[1], col[2], alpha)},
			render.Stop{Pos: 0.55, Color: rgba(255, 255, 255, alpha*0.65)},
			render.Stop{Pos: 1, Color: rgba(col[0], col[1], col[2], 0)})
		c.resetTransform()
	}

	// 4) 闪烁并缓慢上浮的星点
	for _, st := range demoRFStars {
		y := st.y - float32(math.Mod(t*0.0045*float64(st.speed)+float64(st.phase)*0.02, 1.0))
		if y < 0 {
			y += 1
		}
		tw := 0.35 + 0.65*(0.5+0.5*math.Sin(t*1.6*float64(st.speed)+float64(st.phase)))
		sx := box.L + st.x*bw + float32(math.Sin(t*0.25*float64(st.speed)+float64(st.phase)))*bw*0.006
		sy := box.T + y*bh
		r := st.size * (bw / 640.0)
		if r < 0.7 {
			r = 0.7
		}
		al := float32(0.78 * tw)
		switch st.tint {
		case 1:
			c.r.FillEllipse(sx, sy, r, r, rgba(120, 190, 255, al))
		case 2:
			c.r.FillEllipse(sx, sy, r, r, rgba(255, 220, 150, al))
		default:
			c.r.FillEllipse(sx, sy, r, r, rgba(235, 244, 255, al))
		}
		if st.big {
			gr := r * 4.2
			c.r.FillEllipseRadialGradient(sx, sy, gr, gr, sx, sy, gr,
				render.Stop{Pos: 0, Color: rgba(200, 225, 255, float32(0.32*tw))},
				render.Stop{Pos: 0.5, Color: rgba(140, 180, 255, float32(0.10*tw))},
				render.Stop{Pos: 1, Color: rgba(80, 120, 255, 0)})
		}
	}
	c.r.SetAdditive(false)
	return true
}
