package sdl3

import (
	"math"

	"rbeditor/internal/render"
)

// sdlPath 把 SVG 风格路径命令即时展平为多段折线；Fill/Stroke 时直接生成三角形进入统一批次。
type sdlPath struct {
	r      *Renderer
	subs   []subPath
	curX   float32
	curY   float32
	startX float32
	startY float32
	open   bool
}

type subPath struct {
	pts    []pt
	closed bool
}

func (r *Renderer) NewPath() render.Path {
	return &sdlPath{r: r}
}

func (p *sdlPath) MoveTo(x, y float32) {
	p.subs = append(p.subs, subPath{pts: []pt{{x, y}}})
	p.curX, p.curY = x, y
	p.startX, p.startY = x, y
	p.open = true
}

func (p *sdlPath) LineTo(x, y float32) {
	if !p.open || len(p.subs) == 0 {
		return
	}
	sp := &p.subs[len(p.subs)-1]
	sp.pts = append(sp.pts, pt{x, y})
	p.curX, p.curY = x, y
}

func (p *sdlPath) CubicTo(x1, y1, x2, y2, x3, y3 float32) {
	if !p.open || len(p.subs) == 0 {
		return
	}
	sp := &p.subs[len(p.subs)-1]
	x0, y0 := p.curX, p.curY
	// 按控制多边形长度决定细分数，避免小图标过密或大曲线过折。
	approx := math.Hypot(float64(x1-x0), float64(y1-y0)) + math.Hypot(float64(x2-x1), float64(y2-y1)) + math.Hypot(float64(x3-x2), float64(y3-y2))
	n := int(approx / 6)
	if n < 6 {
		n = 6
	}
	if n > 32 {
		n = 32
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		bx := u*u*u*float64(x0) + 3*u*u*t*float64(x1) + 3*u*t*t*float64(x2) + t*t*t*float64(x3)
		by := u*u*u*float64(y0) + 3*u*u*t*float64(y1) + 3*u*t*t*float64(y2) + t*t*t*float64(y3)
		sp.pts = append(sp.pts, pt{float32(bx), float32(by)})
	}
	p.curX, p.curY = x3, y3
}

func (p *sdlPath) QuadTo(cx, cy, x, y float32) {
	if !p.open {
		return
	}
	x0, y0 := p.curX, p.curY
	c1x := x0 + 2.0/3.0*(cx-x0)
	c1y := y0 + 2.0/3.0*(cy-y0)
	c2x := x + 2.0/3.0*(cx-x)
	c2y := y + 2.0/3.0*(cy-y)
	p.CubicTo(c1x, c1y, c2x, c2y, x, y)
}

func (p *sdlPath) ClosePath() {
	if !p.open || len(p.subs) == 0 {
		return
	}
	sp := &p.subs[len(p.subs)-1]
	if len(sp.pts) == 0 || sp.pts[len(sp.pts)-1] != (pt{p.startX, p.startY}) {
		sp.pts = append(sp.pts, pt{p.startX, p.startY})
	}
	sp.closed = true
	p.curX, p.curY = p.startX, p.startY
	p.open = false
}

func (p *sdlPath) EndOpen() {
	if len(p.subs) > 0 {
		p.subs[len(p.subs)-1].closed = false
	}
	p.open = false
}

func (p *sdlPath) Fill(c render.Color) {
	if p.r == nil || len(p.subs) == 0 {
		return
	}
	for _, sp := range p.subs {
		pts := cleanPoly(sp.pts)
		if len(pts) < 3 {
			continue
		}
		tris := triangulate(pts)
		for _, t := range tris {
			p.r.addColoredTri(
				p.r.vertex(t[0].x, t[0].y, c, 0, 0),
				p.r.vertex(t[1].x, t[1].y, c, 0, 0),
				p.r.vertex(t[2].x, t[2].y, c, 0, 0),
			)
		}
	}
	p.subs = p.subs[:0]
	p.open = false
}

func (p *sdlPath) Stroke(c render.Color, width float32, capStyle, join, dash uint32) {
	if p.r == nil || width <= 0 || len(p.subs) == 0 {
		return
	}
	pat := dashPattern(dash)
	for _, sp := range p.subs {
		if len(sp.pts) < 2 {
			continue
		}
		if pat != nil {
			pts := sp.pts
			if sp.closed {
				pts = append(append([]pt(nil), pts...), pts[0])
			}
			p.r.strokeDashedPolyline(pts, c, width, capStyle, scalePattern(pat, width))
			continue
		}
		p.r.strokePolyline(sp.pts, sp.closed, c, width, capStyle, join)
	}
	p.subs = p.subs[:0]
	p.open = false
}

func (p *sdlPath) StrokeDashed(c render.Color, width float32, capStyle, join uint32, dashes []float32) {
	if p.r == nil || width <= 0 || len(dashes) < 2 {
		p.subs = p.subs[:0]
		p.open = false
		return
	}
	for _, sp := range p.subs {
		if len(sp.pts) < 2 {
			continue
		}
		pts := sp.pts
		if sp.closed {
			pts = append(append([]pt(nil), pts...), pts[0])
		}
		p.r.strokeDashedPolyline(pts, c, width, capStyle, dashes)
	}
	p.subs = p.subs[:0]
	p.open = false
}

func (r *Renderer) strokePolyline(pts []pt, closed bool, c render.Color, width float32, capStyle, join uint32) {
	if len(pts) < 2 {
		return
	}
	segPts := pts
	if closed {
		segPts = append(append([]pt(nil), pts...), pts[0])
	}
	for i := 0; i+1 < len(segPts); i++ {
		a, b := segPts[i], segPts[i+1]
		r.drawSegment(a.x, a.y, b.x, b.y, c, width)
	}
	if width > 1 {
		if join == render.JoinRound {
			start := 0
			if closed {
				start = 0
			} else {
				start = 1
				if capStyle == render.CapRound {
					r.FillEllipse(pts[0].x, pts[0].y, width/2, width/2, c)
				}
				r.FillEllipse(pts[len(pts)-1].x, pts[len(pts)-1].y, width/2, width/2, c)
			}
			for i := start; i < len(pts); i++ {
				if closed || (i > 0 && i < len(pts)-1) {
					r.FillEllipse(pts[i].x, pts[i].y, width/2, width/2, c)
				}
			}
		} else {
			if !closed && capStyle == render.CapRound {
				r.FillEllipse(pts[0].x, pts[0].y, width/2, width/2, c)
				r.FillEllipse(pts[len(pts)-1].x, pts[len(pts)-1].y, width/2, width/2, c)
			}
		}
	}
}

func cleanPoly(in []pt) []pt {
	out := make([]pt, 0, len(in))
	for _, p := range in {
		if len(out) > 0 {
			last := out[len(out)-1]
			if math.Abs(float64(p.x-last.x)) < 0.001 && math.Abs(float64(p.y-last.y)) < 0.001 {
				continue
			}
		}
		out = append(out, p)
	}
	if len(out) > 1 {
		first, last := out[0], out[len(out)-1]
		if math.Abs(float64(first.x-last.x)) < 0.001 && math.Abs(float64(first.y-last.y)) < 0.001 {
			out = out[:len(out)-1]
		}
	}
	// 去掉共线冗余点，减小三角化规模。
	if len(out) > 3 {
		clean := make([]pt, 0, len(out))
		n := len(out)
		for i := 0; i < n; i++ {
			prev := out[(i+n-1)%n]
			cur := out[i]
			next := out[(i+1)%n]
			area := (cur.x-prev.x)*(next.y-cur.y) - (cur.y-prev.y)*(next.x-cur.x)
			if math.Abs(float64(area)) < 0.01 {
				continue
			}
			clean = append(clean, cur)
		}
		if len(clean) >= 3 {
			out = clean
		}
	}
	return out
}

func cross2(a, b, c pt) float32 {
	return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
}

func polyArea2(pts []pt) float32 {
	var s float32
	n := len(pts)
	for i := 0; i < n; i++ {
		a, b := pts[i], pts[(i+1)%n]
		s += a.x*b.y - b.x*a.y
	}
	return s
}

func pointInTri(p, a, b, c pt) bool {
	d1 := cross2(a, b, p)
	d2 := cross2(b, c, p)
	d3 := cross2(c, a, p)
	hasNeg := d1 < -0.001 || d2 < -0.001 || d3 < -0.001
	hasPos := d1 > 0.001 || d2 > 0.001 || d3 > 0.001
	return !(hasNeg && hasPos)
}

// triangulate 用耳切法三角化简单多边形；遇到自交/退化时回退扇形，保证不崩溃。
func triangulate(pts []pt) [][3]pt {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sign := float32(1)
	if polyArea2(pts) < 0 {
		sign = -1
	}
	out := make([][3]pt, 0, n-2)
	guard := n*n + 8
	for len(idx) > 3 && guard > 0 {
		guard--
		found := false
		m := len(idx)
		for i := 0; i < m; i++ {
			ia := idx[(i+m-1)%m]
			ib := idx[i]
			ic := idx[(i+1)%m]
			a, b, c := pts[ia], pts[ib], pts[ic]
			if cross2(a, b, c)*sign <= 0.001 {
				continue
			}
			ear := true
			for j := 0; j < m; j++ {
				ij := idx[j]
				if ij == ia || ij == ib || ij == ic {
					continue
				}
				if pointInTri(pts[ij], a, b, c) {
					ear = false
					break
				}
			}
			if ear {
				out = append(out, [3]pt{a, b, c})
				idx = append(idx[:i], idx[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
	if len(idx) == 3 {
		out = append(out, [3]pt{pts[idx[0]], pts[idx[1]], pts[idx[2]]})
	} else if len(idx) > 3 {
		// 回退扇形
		for i := 1; i+1 < len(idx); i++ {
			out = append(out, [3]pt{pts[idx[0]], pts[idx[i]], pts[idx[i+1]]})
		}
	}
	return out
}