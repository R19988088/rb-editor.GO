package ui

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"rbeditor/internal/render"
)

// svgIcon 在 24×24 viewBox 内绘制单条 SVG path（描边或填充），坐标由调用方缩放。
func (c *canvas) svgStroke(d string, x, y, size float32, col render.Color, strokeVB, opacity float32) {
	s := size / 24
	p := c.r.NewPath()
	buildSVGPath(p, d, x, y, s)
	col = col.WithAlpha(col.A * opacity)
	p.Stroke(col, strokeVB*s, render.CapRound, render.JoinRound, render.DashSolid)
}

func (c *canvas) svgFill(d string, x, y, size float32, col render.Color, opacity float32) {
	s := size / 24
	p := c.r.NewPath()
	buildSVGPath(p, d, x, y, s)
	col = col.WithAlpha(col.A * opacity)
	p.Fill(col)
}

func (c *canvas) svgCircleFill(cx, cy, rad, x, y, size float32, col render.Color, opacity float32) {
	s := size / 24
	col = col.WithAlpha(col.A * opacity)
	c.r.FillEllipse(x+cx*s, y+cy*s, rad*s, rad*s, col)
}

func (c *canvas) svgCircleStroke(cx, cy, rad, x, y, size float32, col render.Color, strokeVB, opacity float32) {
	s := size / 24
	col = col.WithAlpha(col.A * opacity)
	c.r.StrokeEllipse(x+cx*s, y+cy*s, rad*s, rad*s, col, strokeVB*s, render.DashSolid)
}

// ── SVG path 解析（支持 M/L/H/V/C/S/Q/T/A/Z 及相对命令）──────────────────

type svgScanner struct {
	src []rune
	pos int
}

func (sc *svgScanner) skipSep() {
	for sc.pos < len(sc.src) {
		r := sc.src[sc.pos]
		if r == ' ' || r == ',' || r == '\n' || r == '\r' || r == '\t' {
			sc.pos++
		} else {
			break
		}
	}
}

func (sc *svgScanner) hasNumber() bool {
	sc.skipSep()
	if sc.pos >= len(sc.src) {
		return false
	}
	r := sc.src[sc.pos]
	return r == '+' || r == '-' || r == '.' || (r >= '0' && r <= '9')
}

func (sc *svgScanner) number() float32 {
	sc.skipSep()
	start := sc.pos
	if sc.pos < len(sc.src) && (sc.src[sc.pos] == '+' || sc.src[sc.pos] == '-') {
		sc.pos++
	}
	for sc.pos < len(sc.src) && unicode.IsDigit(sc.src[sc.pos]) {
		sc.pos++
	}
	if sc.pos < len(sc.src) && sc.src[sc.pos] == '.' {
		sc.pos++
		for sc.pos < len(sc.src) && unicode.IsDigit(sc.src[sc.pos]) {
			sc.pos++
		}
	}
	if sc.pos < len(sc.src) && (sc.src[sc.pos] == 'e' || sc.src[sc.pos] == 'E') {
		sc.pos++
		if sc.pos < len(sc.src) && (sc.src[sc.pos] == '+' || sc.src[sc.pos] == '-') {
			sc.pos++
		}
		for sc.pos < len(sc.src) && unicode.IsDigit(sc.src[sc.pos]) {
			sc.pos++
		}
	}
	v, _ := strconv.ParseFloat(string(sc.src[start:sc.pos]), 64)
	return float32(v)
}

func (sc *svgScanner) flag() bool {
	sc.skipSep()
	if sc.pos < len(sc.src) && (sc.src[sc.pos] == '0' || sc.src[sc.pos] == '1') {
		v := sc.src[sc.pos] == '1'
		sc.pos++
		return v
	}
	return false
}

func buildSVGPath(p *render.Path, d string, tx, ty, s float32) {
	sc := &svgScanner{src: []rune(d)}
	var cmd rune
	var cx, cy, sx, sy float32
	var lastCtrlX, lastCtrlY float32
	var lastCmd rune

	X := func(v float32) float32 { return tx + v*s }
	Y := func(v float32) float32 { return ty + v*s }

	for {
		sc.skipSep()
		if sc.pos >= len(sc.src) {
			break
		}
		r := sc.src[sc.pos]
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			cmd = r
			sc.pos++
			if cmd == 'Z' || cmd == 'z' {
				p.ClosePath()
				cx, cy = sx, sy
				lastCmd = cmd
				continue
			}
		}
		rel := cmd >= 'a' && cmd <= 'z'
		up := cmd
		if rel {
			up = cmd - 'a' + 'A'
		}
		switch up {
		case 'M':
			x, y := sc.number(), sc.number()
			if rel {
				x += cx
				y += cy
			}
			cx, cy = x, y
			sx, sy = x, y
			p.MoveTo(X(x), Y(y))
			cmd = 'L'
			if rel {
				cmd = 'l'
			}
		case 'L':
			x, y := sc.number(), sc.number()
			if rel {
				x += cx
				y += cy
			}
			cx, cy = x, y
			p.LineTo(X(x), Y(y))
		case 'H':
			x := sc.number()
			if rel {
				x += cx
			}
			cx = x
			p.LineTo(X(cx), Y(cy))
		case 'V':
			y := sc.number()
			if rel {
				y += cy
			}
			cy = y
			p.LineTo(X(cx), Y(cy))
		case 'C':
			x1, y1 := sc.number(), sc.number()
			x2, y2 := sc.number(), sc.number()
			x, y := sc.number(), sc.number()
			if rel {
				x1 += cx
				y1 += cy
				x2 += cx
				y2 += cy
				x += cx
				y += cy
			}
			p.CubicTo(X(x1), Y(y1), X(x2), Y(y2), X(x), Y(y))
			lastCtrlX, lastCtrlY = x2, y2
			cx, cy = x, y
		case 'S':
			x2, y2 := sc.number(), sc.number()
			x, y := sc.number(), sc.number()
			if rel {
				x2 += cx
				y2 += cy
				x += cx
				y += cy
			}
			var x1, y1 float32
			if lastCmd == 'C' || lastCmd == 'c' || lastCmd == 'S' || lastCmd == 's' {
				x1 = 2*cx - lastCtrlX
				y1 = 2*cy - lastCtrlY
			} else {
				x1, y1 = cx, cy
			}
			p.CubicTo(X(x1), Y(y1), X(x2), Y(y2), X(x), Y(y))
			lastCtrlX, lastCtrlY = x2, y2
			cx, cy = x, y
		case 'Q':
			qx, qy := sc.number(), sc.number()
			x, y := sc.number(), sc.number()
			if rel {
				qx += cx
				qy += cy
				x += cx
				y += cy
			}
			p.QuadTo(X(qx), Y(qy), X(x), Y(y))
			lastCtrlX, lastCtrlY = qx, qy
			cx, cy = x, y
		case 'T':
			x, y := sc.number(), sc.number()
			if rel {
				x += cx
				y += cy
			}
			var qx, qy float32
			if lastCmd == 'Q' || lastCmd == 'q' || lastCmd == 'T' || lastCmd == 't' {
				qx = 2*cx - lastCtrlX
				qy = 2*cy - lastCtrlY
			} else {
				qx, qy = cx, cy
			}
			p.QuadTo(X(qx), Y(qy), X(x), Y(y))
			lastCtrlX, lastCtrlY = qx, qy
			cx, cy = x, y
		case 'A':
			rx, ry := sc.number(), sc.number()
			rot := sc.number()
			large := sc.flag()
			sweep := sc.flag()
			x, y := sc.number(), sc.number()
			if rel {
				x += cx
				y += cy
			}
			arcToCubic(p, cx, cy, rx, ry, rot, large, sweep, x, y, X, Y)
			cx, cy = x, y
		case 'Z':
			p.ClosePath()
			cx, cy = sx, sy
		default:
			// 未知命令：停止解析，避免死循环
			return
		}
		lastCmd = cmd
		if up == 'M' || up == 'L' || up == 'H' || up == 'V' || up == 'C' || up == 'S' || up == 'Q' || up == 'T' || up == 'A' {
			// 命令字母后带多组参数时继续读取（cmd 保持不变）
			sc.skipSep()
			if sc.pos < len(sc.src) {
				nr := sc.src[sc.pos]
				if !((nr >= 'a' && nr <= 'z') || (nr >= 'A' && nr <= 'Z')) && !sc.hasNumber() {
					break
				}
			}
		}
	}
}

// arcToCubic 把 SVG 椭圆弧（端点参数化）转换为三次贝塞尔段。
func arcToCubic(p *render.Path, x1, y1, rx, ry, phiDeg float32, largeArc, sweep bool, x2, y2 float32, X, Y func(float32) float32) {
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		p.LineTo(X(x2), Y(y2))
		return
	}
	rx = float32(math.Abs(float64(rx)))
	ry = float32(math.Abs(float64(ry)))
	phi := float64(phiDeg) * math.Pi / 180
	sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
	dx2 := float64(x1-x2) / 2
	dy2 := float64(y1-y2) / 2
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2
	rxf, ryf := float64(rx), float64(ry)
	lambda := (x1p*x1p)/(rxf*rxf) + (y1p*y1p)/(ryf*ryf)
	if lambda > 1 {
		sl := math.Sqrt(lambda)
		rxf *= sl
		ryf *= sl
	}
	num := rxf*rxf*ryf*ryf - rxf*rxf*y1p*y1p - ryf*ryf*x1p*x1p
	den := rxf*rxf*y1p*y1p + ryf*ryf*x1p*x1p
	if den == 0 {
		p.LineTo(X(x2), Y(y2))
		return
	}
	coef := math.Sqrt(math.Max(0, num/den))
	if largeArc == sweep {
		coef = -coef
	}
	cxp := coef * (rxf * y1p / ryf)
	cyp := coef * (-ryf * x1p / rxf)
	cx := cosPhi*cxp - sinPhi*cyp + float64(x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + float64(y1+y2)/2

	ang := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		len := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if len == 0 {
			return 0
		}
		c := math.Max(-1, math.Min(1, dot/len))
		a := math.Acos(c)
		if ux*vy-uy*vx < 0 {
			a = -a
		}
		return a
	}
	ux := (x1p - cxp) / rxf
	uy := (y1p - cyp) / ryf
	vx := (-x1p - cxp) / rxf
	vy := (-y1p - cyp) / ryf
	t1 := ang(1, 0, ux, uy)
	dt := ang(ux, uy, vx, vy)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}

	pt := func(t float64) (float32, float32) {
		ct, st := math.Cos(t), math.Sin(t)
		x := cx + rxf*ct*cosPhi - ryf*st*sinPhi
		y := cy + rxf*ct*sinPhi + ryf*st*cosPhi
		return float32(x), float32(y)
	}
	deriv := func(t float64) (float64, float64) {
		ct, st := math.Cos(t), math.Sin(t)
		dx := -rxf*st*cosPhi - ryf*ct*sinPhi
		dy := -rxf*st*sinPhi + ryf*ct*cosPhi
		return dx, dy
	}

	segs := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	if segs < 1 {
		segs = 1
	}
	d := dt / float64(segs)
	alpha := 4.0 / 3.0 * math.Tan(d/4)
	for i := 0; i < segs; i++ {
		a0 := t1 + float64(i)*d
		a1 := a0 + d
		p0x, p0y := pt(a0)
		p1x, p1y := pt(a1)
		d0x, d0y := deriv(a0)
		d1x, d1y := deriv(a1)
		c1x := p0x + float32(alpha*d0x)
		c1y := p0y + float32(alpha*d0y)
		c2x := p1x - float32(alpha*d1x)
		c2y := p1y - float32(alpha*d1y)
		if i == 0 {
			// 起点理论上是 (x1,y1)，直接用其变换坐标避免累计误差
			c1x = x1 + float32(alpha*d0x)
			c1y = y1 + float32(alpha*d0y)
		}
		if i == segs-1 {
			p1x, p1y = x2, y2
		}
		p.CubicTo(X(c1x), Y(c1y), X(c2x), Y(c2y), X(p1x), Y(p1y))
	}
}

// 避免 strings 未使用（保留给后续路径工具）
var _ = strings.TrimSpace