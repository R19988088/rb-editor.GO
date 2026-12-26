package render

import "time"

// 本文件只包含跨平台公共类型与渲染后端接口，不依赖任何操作系统 API。
// Windows 使用 Direct2D 实现（render.go），其它平台使用 SDL3 实现。

// Rect 是 CSS 逻辑像素矩形，内存布局与 D2D1_RECT_F 相同。
type Rect struct {
	L, T, R, B float32
}

func (r Rect) W() float32  { return r.R - r.L }
func (r Rect) H() float32  { return r.B - r.T }
func (r Rect) Empty() bool { return r.R <= r.L || r.B <= r.T }

// Point 是 CSS 逻辑像素坐标点。
type Point struct {
	X, Y float32
}

// Color 是直通（非预乘）RGBA 颜色，分量范围 0..1，与 CSS 颜色一致。
type Color struct {
	R, G, B, A float32
}

// Hex 由 0xRRGGBB 生成不透明颜色。
func Hex(v uint32) Color {
	return Color{
		R: float32((v>>16)&0xFF) / 255,
		G: float32((v>>8)&0xFF) / 255,
		B: float32(v&0xFF) / 255,
		A: 1,
	}
}

// RGBA 由 0..255 整数分量生成颜色。
func RGBA(r, g, b, a uint8) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, float32(a) / 255}
}

// WithAlpha 返回替换透明度后的颜色。
func (c Color) WithAlpha(a float32) Color {
	c.A = a
	return c
}

// Stop 是渐变停靠点。
type Stop struct {
	Pos   float32
	Color Color
}

// 线帽 / 连接 / 虚线样式常量
const (
	CapFlat   = 0
	CapSquare = 1
	CapRound  = 2

	JoinMiter = 0
	JoinBevel = 1
	JoinRound = 2

	DashSolid = 0
	DashDash  = 1
	DashDot   = 2
)

// v3.72：悠久 UI 两款内嵌动态字体族名。
const (
	FontWenYuan    = "WenYuan Serif SC"
	FontJiangCheng = "JiangChengYuanTi"
)

// TextStyle 描述一次文本绘制的样式（数值对应 CSS）。
type TextStyle struct {
	Family     string  // 字体族；空 = "Segoe UI"（中文由系统回退到微软雅黑 UI）
	Size       float32 // CSS font-size（px = DIP）
	Weight     int     // 400 / 500 / 600 / 700 ...
	Color      Color
	Align      int     // 0 左 1 中 2 右
	VAlign     int     // 0 上 1 中 2 下
	LineHeight float32 // CSS line-height（px）；0 = 默认字体行高
	Wrap       bool    // 是否自动换行（默认不换行）
	NoClip     bool    // 是否允许文字溢出绘制矩形（默认裁剪）
	Tabular    bool    // font-variant-numeric: tabular-nums（启用 OpenType tnum）
}

func (st TextStyle) normalized() TextStyle {
	if st.Family == "" {
		st.Family = "Segoe UI"
	}
	if st.Size <= 0 {
		st.Size = 12
	}
	if st.Weight <= 0 {
		st.Weight = 400
	}
	return st
}

// Path 是与平台无关的矢量路径句柄。
type Path interface {
	MoveTo(x, y float32)
	LineTo(x, y float32)
	CubicTo(x1, y1, x2, y2, x3, y3 float32)
	QuadTo(cx, cy, x, y float32)
	ClosePath()
	EndOpen()
	Fill(c Color)
	StrokeDashed(c Color, width float32, capStyle, join uint32, dashes []float32)
	Stroke(c Color, width float32, capStyle, join, dash uint32)
}

// Backend 是 UI 层依赖的跨平台 2D 渲染后端。
// 所有坐标为 CSS 逻辑像素（DIP），由后端按 DPI/窗口像素尺寸映射到物理像素。
type Backend interface {
	Close()
	SetDPI(dpi float32)
	DPI() float32
	Scale() float32
	Size() (float32, float32)
	PixelSize() (int, int)
	Resize(pixelW, pixelH int)
	Begin(canvas Color) bool
	End()

	DrawDashedVLinePhysical(xCenterPx, y0Px, y1Px float32, col Color, scale, onPx, offPx float32)
	FillRect(rect Rect, c Color)
	FillRoundedRect(rect Rect, rx, ry float32, c Color)
	StrokeRoundedRect(rect Rect, rx, ry float32, c Color, width float32)
	FillEllipse(cx, cy, rx, ry float32, c Color)
	StrokeEllipse(cx, cy, rx, ry float32, c Color, width float32, dash uint32)
	DrawLine(x1, y1, x2, y2 float32, c Color, width float32, capStyle, dash uint32)
	DrawLineEx(x1, y1, x2, y2 float32, c Color, width float32, capStyle, join, dash uint32)
	CacheStats() (radial, radialCreates, radialEvicts, linear, linearCreates, linearEvicts, layouts, layoutEvicts int)
	FillLinearGradient(rect Rect, x1, y1, x2, y2 float32, stops ...Stop)
	FillRoundedGradient(rect Rect, rx, ry, x1, y1, x2, y2 float32, stops ...Stop)
	FillRoundedRing(rect Rect, rx, ry, width float32, col Color)
	FillRadialGradient(rect Rect, cx, cy, ox, oy, rx, ry float32, stops ...Stop)
	FillEllipseRadialGradient(cx, cy, rx, ry, ox, oy, gradR float32, stops ...Stop)
	PushClip(rect Rect)
	PopClip()
	SetTransform(m11, m12, m21, m22, dx, dy float32)
	ResetTransform()
	SetAdditive(on bool)
	SupportsAdditive() bool

	HasCustomFont(family string) bool
	AddImage(name string, data []byte) error
	HasImage(name string) bool
	PutImage(name string, w, h int, rgba []byte)
	PutImagePremultipliedBGRA(name string, w, h int, px []byte)
	ImageSize(name string) (int, int)
	DrawImage(name string, dst Rect)
	DrawImageExact(name string, dst Rect)
	DrawImageOpacity(name string, dst Rect, opacity float32)
	DrawImageOpacityExact(name string, dst Rect, opacity float32)
	RemoveImage(name string)
	Prewarm(name string)
	WarmStep(budget time.Duration) bool
	WarmDone() bool

	NewPath() Path
	Text(text string, rect Rect, st TextStyle)
	Measure(text string, st TextStyle) (float32, float32)
}