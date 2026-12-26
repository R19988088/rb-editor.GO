package ui

import (
	"path/filepath"

	"rbeditor/internal/rb"
	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── 导出 .rb 弹窗（对应 Dialogs.tsx 的 ExportDialog）─────────────────────

// exportRows 把校验结果拆成错误（全列）与警告（最多 8 条），与网页版一致。
func (a *App) exportRows(m *modalState) (errs []issueRow, warns []issueRow) {
	for _, it := range m.exportIssues {
		if it.level == "error" {
			errs = append(errs, it)
			continue
		}
		if len(warns) < 8 {
			warns = append(warns, it)
		}
	}
	return
}

func (a *App) exportRowCount(m *modalState) int {
	e, w := a.exportRows(m)
	return len(e) + len(w)
}

const (
	exportRowH   = 18.7 // 11px × line-height 1.7
	exportListH  = 140
	exportInputH = 30
)

func (a *App) exportBodyHeight(c *canvas, m *modalState) float32 {
	lhLabel := c.lh("导出前校验", 11, 400)
	h := float32(16) + lhLabel
	if len(m.exportIssues) == 0 {
		h += 8 + c.lh("没有发现问题 ✓", 9.5, 400)
	} else {
		listH := float32(a.exportRowCount(m)) * exportRowH
		if listH > exportListH {
			listH = exportListH
		}
		h += 14 + listH
	}
	h += exportInputH
	h += 16 + lhLabel + 8
	w := m.body.W()
	if w <= 0 {
		w = 704
	}
	lines := a.wrapText(exportEntriesHint, 9.5, 400, w)
	h += float32(len(lines)) * 14.73
	return h
}

func (a *App) drawExportBody(c *canvas, m *modalState) {
	x := m.body.L
	y := m.body.T + 16
	lhLabel := c.lh("导出前校验", 11, 400)
	stLabel := c.textStyle(11, 400, render.Hex(0x7f8da3))
	c.textLeft("导出前校验", x, y, lhLabel, stLabel)
	y += lhLabel

	errs, warns := a.exportRows(m)
	if len(m.exportIssues) == 0 {
		y += 8
		a.drawHintText(c, "没有发现问题 ✓", x, y, m.body.W())
		y += c.lh("没有发现问题 ✓", 9.5, 400)
	} else {
		y += 14
		listH := float32(len(errs)+len(warns)) * exportRowH
		if listH > exportListH {
			listH = exportListH
		}
		c.r.PushClip(rect(x, y, m.body.W(), listH))
		yy := y
		stErr := c.monoStyle(11, 400, render.Hex(0xff8095))
		stWarn := c.monoStyle(11, 400, render.Hex(0xffcc7a))
		for _, it := range errs {
			c.textLeft("✕ "+it.text, x+2, yy, exportRowH, stErr)
			yy += exportRowH
		}
		for _, it := range warns {
			c.textLeft("! "+it.text, x+2, yy, exportRowH, stWarn)
			yy += exportRowH
		}
		c.r.PopClip()
		y += listH
	}

	// 文件名（.form--2 > .frow--wide：104px 标签 + gap 10 + 输入框）
	stLbl := c.textStyle(11, 400, render.Hex(0x7f8da3))
	c.textLeft("文件名", x, y+(exportInputH-c.lh("文件名", 11, 400))/2, exportInputH, stLbl)
	box := rect(x+104+10, y, m.body.W()-104-10, exportInputH)
	c.roundBoxBorder(box.L, box.T, box.W(), box.H(), 7, render.Hex(0x0a1018), render.Hex(0x222e42), c.bw)
	stName := c.textStyle(11.5, 400, render.Hex(0xb7c5d8))
	c.textLeft(m.exportName, box.L+10, box.T+(box.H()-c.lh(m.exportName, 11.5, 400))/2, box.H(), stName)
	y += exportInputH

	// 会写回的条目（.fgroup margin-top 16 + gap 8）
	y += 16
	c.textLeft("会写回的条目", x, y, lhLabel, stLabel)
	y += lhLabel + 8
	a.drawHintText(c, exportEntriesHint, x, y, m.body.W())
}

// doExport 校验通过后真正生成并写盘（对应网页版 doExport：重新打包 + 下载）。
func (a *App) doExport() {
	issues := a.exportIssues()
	if rb.HasError(issues) {
		a.showToast("谱面还有错误，先修掉再导出", true)
		return
	}
	raw := a.rawForExport()
	if len(raw.Keys) == 0 && len(a.project.audioBytes) == 0 {
		msgBox(a.hwnd, "导出需要音频或一个原始 .rb 包", platform.MBOK|platform.MBIconError)
		return
	}
	bytes, err := a.buildExportBytes()
	if err != nil {
		msgBox(a.hwnd, "导出失败："+err.Error(), platform.MBOK|platform.MBIconError)
		return
	}
	path, ok := platform.SaveFileDialog(a.hwnd, "导出 .rb 谱面", [][2]string{
		{"RB 谱面 (*.rb)", "*.rb"},
	}, a.songName()+".rb", "rb", a.project.lastDir)
	if !ok {
		return
	}
	if err := writeFileAtomic(path, bytes); err != nil {
		msgBox(a.hwnd, "导出失败："+err.Error(), platform.MBOK|platform.MBIconError)
		return
	}
	a.project.lastDir = filepath.Dir(path)
	a.project.lastRuby = path
	a.showToast("已导出到 "+path, false)
}
