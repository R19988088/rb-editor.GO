package ui

import (
	"fmt"
	"math"
	"os"

	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── 设置封面弹窗（对应 Dialogs.tsx 的 CoverDialog + styles.css .dropzone）──

const (
	coverZoneW = 220
	coverPad   = 12
	coverGap   = 7
)

// coverZone 返回 dropzone 外框（220 宽，居中，纵向自然高度）。
func (a *App) coverZone(m *modalState) render.Rect {
	h := float32(coverPad*2) + (coverZoneW - 2*coverPad) + coverGap + 15
	return rect(m.body.L+(m.body.W()-coverZoneW)/2, m.body.T, coverZoneW, h)
}

// coverPreviewTex 返回预览要用的纹理名：新选图 > 当前工程封面 > 默认 cover.png。
func (a *App) coverPreviewTex(m *modalState) string {
	name := ""
	var data []byte
	if len(m.coverBytes) > 0 {
		name = m.coverTex
		data = m.coverBytes
	} else if len(a.project.meta.Cover) > 0 {
		name = m.coverBaseTex
		data = a.project.meta.Cover
	}
	if name != "" {
		return name
	}
	if len(data) > 0 {
		a.coverSeq++
		name = fmt.Sprintf("coverdlg%d", a.coverSeq)
		if err := a.r.AddImage(name, data); err != nil {
			return "cover"
		}
		if len(m.coverBytes) > 0 {
			m.coverTex = name
		} else {
			m.coverBaseTex = name
		}
		return name
	}
	return "cover"
}

func (a *App) drawCoverBody(c *canvas, m *modalState) {
	z := a.coverZone(m)
	c.roundBox(z.L, z.T, z.W(), z.H(), 10, render.Hex(0x0c121b))
	a.dashedRoundRect(z, 10, render.Hex(0x2c3a4f), c.bw)

	prev := rect(z.L+coverPad, z.T+coverPad, coverZoneW-2*coverPad, coverZoneW-2*coverPad)
	tex := a.coverPreviewTex(m)
	if tex != "" && a.r.HasImage(tex) {
		a.drawCoverCropped(c, tex, prev)
		// 圆角遮罩（object-fit: cover + border-radius: 8px）
		a.maskRoundCorners(c, prev, 8, render.Hex(0x0c121b))
	} else {
		c.roundBox(prev.L, prev.T, prev.W(), prev.H(), 8, render.Hex(0x131c29))
	}

	st := c.textStyle(11, 400, render.Hex(0x93a2b8))
	st.Align = 1
	st.VAlign = 1
	c.text("点击选择图片", rect(prev.L, prev.B+coverGap, prev.W(), 15), st)
}

// drawCoverCropped 按 object-fit: cover 把纹理铺满 dst。
func (a *App) drawCoverCropped(c *canvas, tex string, dst render.Rect) {
	iw, ih := a.r.ImageSize(tex)
	if iw <= 0 || ih <= 0 {
		return
	}
	scale := float32(math.Max(float64(dst.W()/float32(iw)), float64(dst.H()/float32(ih))))
	dw := float32(iw) * scale
	dh := float32(ih) * scale
	dx := dst.L + (dst.W()-dw)/2
	dy := dst.T + (dst.H()-dh)/2
	c.r.PushClip(dst)
	c.r.DrawImage(tex, rect(dx, dy, dw, dh))
	c.r.PopClip()
}

// maskRoundCorners 用背景色盖掉矩形四角，模拟 border-radius（PushClip 只支持矩形）。
func (a *App) maskRoundCorners(c *canvas, r render.Rect, rad float32, col render.Color) {
	steps := int(math.Ceil(float64(rad)))
	for i := 0; i < steps; i++ {
		y := float32(i) + 0.5
		dy := rad - y
		dx := rad - float32(math.Sqrt(float64(rad*rad-dy*dy)))
		c.fillRaw(r.L, r.T+float32(i), dx, 1, col)
		c.fillRaw(r.R-dx, r.T+float32(i), dx, 1, col)
		c.fillRaw(r.L, r.B-float32(i)-1, dx, 1, col)
		c.fillRaw(r.R-dx, r.B-float32(i)-1, dx, 1, col)
	}
}

// dashedRoundRect 画 1px 虚线圆角边框（四边直线 + 四角圆弧近似）。
func (a *App) dashedRoundRect(r render.Rect, rad float32, col render.Color, w float32) {
	top := r.T + w/2
	bot := r.B - w/2
	left := r.L + w/2
	right := r.R - w/2
	a.r.DrawLine(left+rad, top, right-rad, top, col, w, render.CapFlat, render.DashDash)
	a.r.DrawLine(left+rad, bot, right-rad, bot, col, w, render.CapFlat, render.DashDash)
	a.r.DrawLine(left, top+rad, left, bot-rad, col, w, render.CapFlat, render.DashDash)
	a.r.DrawLine(right, top+rad, right, bot-rad, col, w, render.CapFlat, render.DashDash)
	// 四角：用短弧近似虚线走向
	cx := [4]float32{left + rad, right - rad, right - rad, left + rad}
	cy := [4]float32{top + rad, top + rad, bot - rad, bot - rad}
	for k := 0; k < 4; k++ {
		sign := [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}[k]
		for seg := 0; seg < 3; seg++ {
			ang0 := float64(seg) * math.Pi / 6
			ang1 := float64(seg+1) * math.Pi / 6
			x0 := cx[k] + sign[0]*rad*float32(math.Cos(ang0))
			y0 := cy[k] + sign[1]*rad*float32(math.Sin(ang0))
			x1 := cx[k] + sign[0]*rad*float32(math.Cos(ang1))
			y1 := cy[k] + sign[1]*rad*float32(math.Sin(ang1))
			a.r.DrawLine(x0, y0, x1, y1, col, w, render.CapFlat, render.DashSolid)
		}
	}
}

func (a *App) coverMouseDown(m *modalState, x, y float32) {
	z := a.coverZone(m)
	if !inRect(x, y, z.L, z.T, z.W(), z.H()) {
		return
	}
	path, ok := platform.OpenFileDialog(a.hwnd, "选择封面图片", [][2]string{
		{"图片 (*.png;*.jpg;*.jpeg)", "*.png;*.jpg;*.jpeg"},
		{"所有文件 (*.*)", "*.*"},
	}, a.project.lastDir)
	if !ok || path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		a.showToast("读取图片失败："+err.Error(), true)
		return
	}
	// 校验能否解码（网页版 accept 只允许 png/jpeg）
	a.coverSeq++
	name := fmt.Sprintf("coverchk%d", a.coverSeq)
	if err := a.r.AddImage(name, data); err != nil {
		a.showToast("不支持的图片格式，请使用 PNG 或 JPEG", true)
		return
	}
	m.coverBytes = data
	m.coverTex = name
}

// applyCover 写回封面（nil = 清除）。
func (a *App) applyCover(b []byte) {
	a.setMeta(a.project.meta.Info, b)
}
