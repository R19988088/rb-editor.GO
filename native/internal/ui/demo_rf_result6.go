package ui

import (
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.62：悠久（6 代）官方结算画面。
//
// 素材全部取自原版 ReflecBeat 悠久のリフレシア 解包（RB_悠久/assets）：bg_00 背景、
// result 面板（result_base_03 原版日文烘焙 + result_sc 数字贴图 + result_rank_l 评级）、
// 顶部乐曲信息条（music/main_base、难度徽章、BPM 数字）以及 120 帧官方入场动画
// clear_00 / failed_00（AFP 60fps，原版 result_ifs）。布局坐标逐项对齐原版
// internal/game/screen_result.go（768×1360 逻辑画布），在编辑器演示场地框内等比缩放。

const (
	demoRFResultIntroFPS     = 60.0
	demoRFResultIntroFrames  = 120
	demoRFResultIntroMS      = demoRFResultIntroFrames / demoRFResultIntroFPS * 1000.0
	demoRFResultLogicalW     = 768.0
	demoRFResultLogicalH     = 1360.0
	demoRFResultRankNone     = 0
	demoRFResultCoverTexName = "r6resultcover"
)

type demoRFResult6Data struct {
	Score       int
	Just        int
	Great       int
	Good        int
	Keep        int
	Miss        int
	JustReflec  int
	MaxCombo    int
	TheoryCombo int
	ARBP        int // 达成率 ×10000（0..10000）
	Rank        int // 0..6 → C,B,A,AA,AAA,AAA+,S
	Clear       bool
	Excellent   bool
	NewRecord   bool
	ComboBonus  int // 曲末连击奖励（分数已含）
	PrevBestBP  int // 历史最佳达成率 ×100；-1=本次会话无历史
	SkillPoint  int
	TotalSkill  int
	RedJust     int
	RedTotal    int
	BlueJust    int
	BlueTotal   int
}

func demoRFRankFromBP(bp int) int {
	thresholds := [6]int{5500, 6500, 8000, 9000, 9500, 9800}
	rank := 0
	for _, th := range thresholds {
		if bp >= th {
			rank++
		}
	}
	return rank
}

func demoRFRankName(rank int) string {
	names := [7]string{"C", "B", "A", "AA", "AAA", "AAA+", "S"}
	if rank < 0 || rank >= len(names) {
		return "C"
	}
	return names[rank]
}

func demoRFClearThresholdBP(diff string) int {
	switch diff {
	case string(chart.Basic):
		return 5500
	case string(chart.Medium):
		return 6500
	default:
		return 7500
	}
}

// buildDemoRFResult6 用与 HUD 完全一致的 6 代计分/达成率规则
// （demoRFStatsAt：JUST 6 / GREAT 4 / GOOD 2 / KEEP 1、连击奖励、AR = 加权分 / 6×units）
// 生成结算数据；RANK 阈值取 RecollectBeat rbsim score.rs（C/B/A/AA/AAA/AAA+/S）。
func (a *App) buildDemoRFResult6(d *demoState) demoRFResult6Data {
	var out demoRFResult6Data
	if d == nil {
		return out
	}
	base := demoRFBaseObjects(d)
	st := demoRFStatsAt(d.hits, len(d.hits), d.two, d.diff, base)
	j := st.Judges[0]
	out.Score = st.Score[0]
	out.Just = j[0]
	out.Great = j[1]
	out.Good = j[2]
	out.Keep = j[3]
	out.Miss = j[4]
	out.JustReflec = st.Launches[0]
	out.MaxCombo = st.MaxCombo[0]
	out.TheoryCombo = st.Total[0]
	bp := int(math.Floor(st.Achieve[0]*10000.0 + 1e-6))
	if bp < 0 {
		bp = 0
	}
	if bp > 10000 {
		bp = 10000
	}
	out.ARBP = bp
	out.Rank = demoRFRankFromBP(bp)
	out.Clear = bp >= demoRFClearThresholdBP(d.diff)
	out.Excellent = bp >= 10000
	if st.Total[0] > 0 && st.Judged[0] == st.Total[0] {
		cb := st.MaxCombo[0] * 50 / st.Total[0]
		if cb > 50 {
			cb = 50
		}
		out.ComboBonus = cb
	}
	if d.rfBestDone {
		out.PrevBestBP = d.rfPrevBestBP
	} else {
		out.PrevBestBP = -1
	}
	out.NewRecord = out.PrevBestBP < 0 || bp > out.PrevBestBP
	// JUST COLLECTION：红/蓝两侧各自统计（全谱全部判定事件，含长按/滑条节点）。
	for i := range d.hits {
		h := d.hits[i]
		g := demoRFFracGrade(h)
		if h.side == chart.SideBlue {
			out.BlueTotal++
			if g == int(demoJudgeJust) {
				out.BlueJust++
			}
		} else {
			out.RedTotal++
			if g == int(demoJudgeJust) {
				out.RedJust++
			}
		}
	}
	// 原版演示 Skill Point 规则（确定性、随谱面/成绩变化）。
	out.SkillPoint = 80 + int(float64(bp)/100.0*3.2) + base[0]%40
	out.TotalSkill = 1240 + out.SkillPoint
	return out
}

// demoRFBestKey 是会话历史最佳的键：曲名 + 难度（同一工程内区分曲目与难度）。
func (a *App) demoRFBestKey(d *demoState) string {
	title := ""
	if d != nil {
		title = d.title
	}
	if a != nil {
		if t := rbStr(a.project.meta.Info.Title); t != "" {
			title = t
		}
	}
	diff := ""
	if d != nil {
		diff = d.diff
	}
	return title + "|" + diff
}

// demoRFPrevBestBP 返回本次会话内该曲目/难度的历史最佳达成率（×100 bp）；无历史返回 -1。
func (a *App) demoRFPrevBestBP(d *demoState) int {
	if a == nil || a.demoBestAR == nil {
		return -1
	}
	if v, ok := a.demoBestAR[a.demoRFBestKey(d)]; ok {
		return v
	}
	return -1
}

// demoRFRememberBest 把本次达成率写入会话历史最佳（只增不减）。
func (a *App) demoRFRememberBest(d *demoState, bp int) {
	if a == nil {
		return
	}
	if a.demoBestAR == nil {
		a.demoBestAR = map[string]int{}
	}
	k := a.demoRFBestKey(d)
	if v, ok := a.demoBestAR[k]; !ok || bp > v {
		a.demoBestAR[k] = bp
	}
}

// demoRFComma 给分数加千位分隔逗号（如 9,123）。
func demoRFComma(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b []byte
	lead := len(s) % 3
	if lead > 0 {
		b = append(b, s[:lead]...)
		if len(s) > lead {
			b = append(b, ',')
		}
	}
	for i := lead; i < len(s); i += 3 {
		if i > lead || lead == 0 && i > 0 {
			b = append(b, ',')
		}
		b = append(b, s[i:i+3]...)
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// ── 官方入场动画 AFP（clear_00 / failed_00） ────────────────────────────────

type demoRFIntroRef struct {
	Rect []float64 `json:"rect"`
	Col  []float64 `json:"col"`
	Tex  string    `json:"tex"`
}

type demoRFIntroAnim struct {
	Frames    int              `json:"frames"`
	FPS       float64          `json:"fps"`
	Refs      []demoRFIntroRef `json:"refs"`
	FrameData [][][]float64    `json:"frame_data"`
}

var (
	demoRFIntroMu    sync.Mutex
	demoRFIntroCache = map[bool]*demoRFIntroAnim{}
)

func demoRFIntroAnimFor(clear bool) *demoRFIntroAnim {
	demoRFIntroMu.Lock()
	defer demoRFIntroMu.Unlock()
	if anim, ok := demoRFIntroCache[clear]; ok {
		return anim
	}
	name := "r6/anim/failed_00.json"
	if clear {
		name = "r6/anim/clear_00.json"
	}
	data, err := assets.Read(name)
	if err != nil {
		demoRFIntroCache[clear] = nil
		return nil
	}
	var anim demoRFIntroAnim
	if err := json.Unmarshal(data, &anim); err != nil || len(anim.FrameData) == 0 {
		demoRFIntroCache[clear] = nil
		return nil
	}
	demoRFIntroCache[clear] = &anim
	return &anim
}

// demoRFResultStartMS 返回悠久结算入场动画的起算墙钟毫秒。
// 有全连/EXC 演出时排在演出之后；点击跳过演出时把 resultStartMS 设为当前时刻。
func (a *App) demoRFResultStartMS(d *demoState) float64 {
	if d == nil || d.finishAtMS <= 0 {
		return 0
	}
	if d.resultStartMS > 0 {
		return d.resultStartMS
	}
	start := d.finishAtMS
	if a.demoRFClearShowKind(d) != 0 {
		start += demoRFClearShowMS
	}
	return start
}

func (a *App) demoRFResultElapsedMS(d *demoState, nowMS float64) float64 {
	start := a.demoRFResultStartMS(d)
	if start <= 0 {
		return -1
	}
	return nowMS - start
}

// demoRFResultIntroActiveAt 报告 nowMS 时悠久结算入场动画是否正在播放。
func (a *App) demoRFResultIntroActiveAt(d *demoState, nowMS float64) bool {
	if d == nil || d.phase != demoFinished || !d.isReflesia() || d.resultIntroSkip {
		return false
	}
	age := a.demoRFResultElapsedMS(d, nowMS)
	return age >= 0 && age < demoRFResultIntroMS
}

// demoRFResultPanelReadyAt 报告 nowMS 时是否已进入结算详细分数面板。
func (a *App) demoRFResultPanelReadyAt(d *demoState, nowMS float64) bool {
	if d == nil || d.phase != demoFinished || !d.isReflesia() {
		return false
	}
	age := a.demoRFResultElapsedMS(d, nowMS)
	if age < 0 {
		return false
	}
	return d.resultIntroSkip || age >= demoRFResultIntroMS
}

// demoRFResultNextRect 返回原版「次へ」按钮在屏幕坐标里的矩形（供点击退出演示）。
func demoRFResultNextRect(L demoLayout) uiRect {
	v := L.courtR
	u := (v.boxR - v.boxL) / demoRFResultLogicalW
	return uiRect{
		L: v.boxL + 504*u,
		T: v.boxT + 1188*u,
		R: v.boxL + 744*u,
		B: v.boxT + 1278*u,
	}
}

func (a *App) prepareDemoResultCover(d *demoState) {
	if d == nil || a.r == nil {
		return
	}
	d.resultCoverTex = "cover"
	if len(a.project.meta.Cover) == 0 {
		return
	}
	a.r.RemoveImage(demoRFResultCoverTexName)
	if err := a.r.AddImage(demoRFResultCoverTexName, a.project.meta.Cover); err == nil {
		d.resultCoverTex = demoRFResultCoverTexName
	}
}

// demoRFResultMeta 读取工程曲名/艺术家/BPM/难度等级（测试或空工程时安全回退）。
func (a *App) demoRFResultMeta(d *demoState) (title, artist string, bpm int, levels [4]int, diffIdx int) {
	title = ""
	if d != nil {
		title = d.title
	}
	levels = [4]int{1, 1, 1, 1}
	if a != nil {
		info := &a.project.meta.Info
		if t := rbStr(info.Title); t != "" {
			title = t
		}
		artist = info.ArtistStr()
		if info.BpmMax != nil && *info.BpmMax > 0 {
			bpm = int(math.Round(*info.BpmMax))
		} else if info.BpmMin != nil && *info.BpmMin > 0 {
			bpm = int(math.Round(*info.BpmMin))
		}
		if lv := info.Levels; lv != nil {
			h := int(math.Round(lv.Hard))
			levels[0], levels[1], levels[2] = int(math.Round(lv.Basic)), int(math.Round(lv.Medium)), h
			levels[3] = int(math.Round(lv.Special))
			if levels[3] <= 0 {
				levels[3] = h
			}
		}
	}
	for i := range levels {
		if levels[i] < 1 {
			levels[i] = 1
		}
		if levels[i] > 15 {
			levels[i] = 15
		}
	}
	if bpm <= 0 && d != nil && len(d.bpms) > 0 {
		bpm = int(math.Round(d.bpms[0].Bpm))
	}
	if bpm < 0 {
		bpm = 0
	}
	if bpm > 999 {
		bpm = 999
	}
	diffIdx = 0
	if d != nil {
		switch d.diff {
		case string(chart.Medium):
			diffIdx = 1
		case string(chart.Hard):
			diffIdx = 2
		case string(chart.Special):
			diffIdx = 3
		}
	}
	return
}

func demoRFTruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max-1]) + "…"
}

// drawDemoRFResult6 绘制悠久官方结算画面；返回 true 表示已接管完成画面。
func (a *App) drawDemoRFResult6(c *canvas, L demoLayout) bool {
	d := a.demo
	if c == nil || c.r == nil || d == nil || !d.isReflesia() || d.phase != demoFinished {
		return false
	}
	if !c.r.HasImage("r6/bg/bg_00") || !c.r.HasImage("r6/result/result_base_03") {
		return false
	}
	nowMS := float64(time.Now().UnixMilli())
	age := a.demoRFResultElapsedMS(d, nowMS)
	if age < 0 {
		return false
	}
	v := L.courtR
	u := (v.boxR - v.boxL) / float32(demoRFResultLogicalW)
	box := render.Rect{L: v.boxL, T: v.boxT, R: v.boxR, B: v.boxB}

	c.r.PushClip(box)
	defer func() {
		c.r.SetAdditive(false)
		c.resetTransform()
		c.r.PopClip()
	}()

	// 背景 bg_00（768×1360）。
	c.r.DrawImage("r6/bg/bg_00", box)

	res := a.buildDemoRFResult6(d)
	anim := demoRFIntroAnimFor(res.Clear)
	if !d.resultIntroSkip && age < demoRFResultIntroMS && anim != nil {
		frame := int(age / 1000.0 * demoRFResultIntroFPS)
		if frame < 0 {
			frame = 0
		}
		if frame >= len(anim.FrameData) {
			frame = len(anim.FrameData) - 1
		}
		a.drawDemoRFIntroFrame(c, box, u, anim, frame)
		return true
	}
	a.drawDemoRFResultPanel(c, box, u, res, d)
	return true
}

// drawDemoRFIntroFrame 按原版 blitAFP 语义绘制一帧入场动画。
// 记录格式：[ref, a, b, c, d, tx, ty, r, g, b, alpha, additive]。
func (a *App) drawDemoRFIntroFrame(c *canvas, box render.Rect, u float32, anim *demoRFIntroAnim, frame int) {
	recs := anim.FrameData[frame]
	for _, rec := range recs {
		if len(rec) < 12 {
			continue
		}
		refIdx := int(rec[0])
		if refIdx < 0 || refIdx >= len(anim.Refs) {
			continue
		}
		ref := anim.Refs[refIdx]
		alpha := float32(rec[10]) / 255.0
		if alpha <= 0 {
			continue
		}
		ma, mb, mc, md := float32(rec[1]), float32(rec[2]), float32(rec[3]), float32(rec[4])
		tx, ty := float32(rec[5]), float32(rec[6])
		additive := rec[11] != 0
		if ref.Tex == "" {
			// 纯色矩形：rect=[w,h]，col=[r,g,b,a]，矩阵仅平移。
			w, h := float32(demoRFResultLogicalW), float32(demoRFResultLogicalH)
			if len(ref.Rect) >= 2 {
				w, h = float32(ref.Rect[0]), float32(ref.Rect[1])
			}
			col := rgba(0, 0, 0, alpha)
			if len(ref.Col) >= 4 {
				col = rgba(float32(ref.Col[0])/255, float32(ref.Col[1])/255, float32(ref.Col[2])/255, alpha*float32(ref.Col[3])/255)
			}
			dst := render.Rect{
				L: box.L + tx*u,
				T: box.T + ty*u,
				R: box.L + (tx+w*ma)*u,
				B: box.T + (ty+h*md)*u,
			}
			c.r.FillRect(dst, col)
			continue
		}
		tex := "r6/result/" + ref.Tex
		iw, ih := c.r.ImageSize(tex)
		if iw <= 0 || ih <= 0 {
			continue
		}
		c.r.SetAdditive(additive)
		c.r.SetTransform(ma*u, mb*u, mc*u, md*u, box.L+tx*u, box.T+ty*u)
		c.r.DrawImageOpacity(tex, render.Rect{L: 0, T: 0, R: float32(iw), B: float32(ih)}, alpha)
		if additive {
			c.r.SetAdditive(false)
		}
	}
	c.resetTransform()
}

// drawDemoRFResultPanel 绘制原版详细分数结算面板（768×1360 坐标等比映射）。
func (a *App) drawDemoRFResultPanel(c *canvas, box render.Rect, u float32, res demoRFResult6Data, d *demoState) {
	mx := func(x float32) float32 { return box.L + x*u }
	my := func(y float32) float32 { return box.T + y*u }
	blit := func(name string, x, y, w, h float32) {
		c.r.DrawImage(name, render.Rect{L: mx(x), T: my(y), R: mx(x + w), B: my(y + h)})
	}
	txt := func(s string, x, y, w, h, size float32, weight int, col render.Color, align int) {
		st := c.textStyle(size*u, weight, col)
		st.Align = align
		st.VAlign = 1
		c.text(s, render.Rect{L: mx(x), T: my(y), R: mx(x + w), B: my(y + h)}, st)
	}
	diffKeys := [4]string{"b", "m", "h", "wh"}
	title, artist, bpm, levels, diffIdx := a.demoRFResultMeta(d)
	title = demoRFTruncateRunes(title, 17)
	artist = demoRFTruncateRunes(artist, 16)

	// ── 顶部乐曲信息面板（与选曲画面同几何 main_base 752×270 @ (8,14)） ──
	const ox, oy = float32(8.0), float32(14.0)
	blit("r6/music/main_base", ox, oy, 752, 270)
	blit("r6/music/main_kazari_ball_b", ox+14, oy+12, 16, 16)
	blit("r6/music/main_kazari_ball_b", ox+724, oy+243, 16, 16)
	blit("r6/music/main_mj_base_b", ox+36, oy+26, 218, 218)
	cover := "cover"
	if d != nil && d.resultCoverTex != "" && c.r.HasImage(d.resultCoverTex) {
		cover = d.resultCoverTex
	}
	if cover == "cover" || c.r.HasImage(cover) {
		blit(cover, ox+39, oy+29, 212, 212)
	}
	ink := render.RGBA(0x47, 0x24, 0x12, 0xff)
	inkSoft := render.RGBA(0x6b, 0x43, 0x2a, 0xff)
	cream := render.RGBA(0xff, 0xe9, 0xb8, 0xff)
	gold := render.RGBA(0xff, 0xdf, 0x82, 0xff)
	txt(title, ox+269, oy+66, 240, 30, 16, 600, ink, 0)
	txt(artist, ox+269, oy+114, 240, 28, 14, 500, inkSoft, 0)

	// BPM 数字贴图（bpm_as_00..09，右侧 bpm_as_10 为 “BPM” 小标）。
	bpmDigits := fmt.Sprintf("%d", bpm)
	if len(bpmDigits) > 3 {
		bpmDigits = bpmDigits[:3]
	}
	for i := 0; i < len(bpmDigits); i++ {
		ch := bpmDigits[i]
		if ch >= '0' && ch <= '9' {
			blit(fmt.Sprintf("r6/result/bpm_as_%02d", int(ch-'0')), ox+318+11*float32(i), oy+25, 18, 22)
		}
	}
	blit("r6/result/bpm_as_10", ox+353, oy+30, 22, 12)

	// 难度标题 + 四档难度徽章。
	blit("r6/music/main_dif_"+diffKeys[diffIdx], ox+271, oy+166, 92, 16)
	for i := 0; i < 4; i++ {
		key := diffKeys[i]
		bx := ox + 274 + 54*float32(i)
		by := oy + 186
		blit("r6/music/main_dif_base_"+key, bx, by, 52, 52)
		if i == diffIdx {
			blit("r6/music/main_dif_select", bx-13, by-5, 78, 62)
		}
		blit("r6/music/main_dif_title_"+key, bx+1, by-3, 50, 24)
		lv := levels[i]
		if lv < 1 {
			lv = 1
		}
		if lv > 15 {
			lv = 15
		}
		blit(fmt.Sprintf("r6/music/main_difas_%s_%02d", key, lv-1), bx+8, by+12, 36, 32)
	}

	// CLEAR / FAILED 纹章、NEW RECORD、AR 小字。
	if res.Clear {
		blit("r6/result/clear_font_all", 498, 36, 232, 96)
	} else {
		blit("r6/result/failed_font_all", 505, 48, 218, 74)
	}
	if res.NewRecord {
		blit("r6/result/sc_newrecord_00", 540, 160, 180, 36)
	}
	txt(fmt.Sprintf("AR %.2f%%  /  %s", float64(res.ARBP)/100.0, demoRFRankName(res.Rank)),
		474, 190, 250, 28, 18, 700, ink, 2)

	// 大 RANK 图与 EXCELLENT。
	blit(fmt.Sprintf("r6/result/result_rank_l_%02d", res.Rank), 303, 306, 162, 82)
	if res.Excellent {
		textShadow(c, "EXCELLENT", box.L+box.W()/2, box.T+268*u, 24*u, gold, 1)
	}
	// 分数摘要行（原版 screen_result.go y=396：SCORE / COMBO BONUS / PREV BEST，居中 18 号白字带阴影）。
	prevBest := "--.--%"
	if res.PrevBestBP >= 0 {
		prevBest = fmt.Sprintf("%.2f%%", float64(res.PrevBestBP)/100.0)
	}
	textShadow(c, fmt.Sprintf("SCORE %s   COMBO BONUS +%d   PREV BEST %s", demoRFComma(res.Score), res.ComboBonus, prevBest),
		box.L+box.W()/2, box.T+396*u, 18*u, rgba(1, 1, 1, 0.96), 1)

	// ── 詳細スコア面板 result_base_03（原版日文烘焙，750×382 @ (9,430)） ──
	const px, py = float32(9.0), float32(430.0)
	blit("r6/result/result_base_03", px, py, 750, 382)
	valRight := px + 350
	labLeft := px + 24

	// SCORE：数字贴图 result_sc_00..09（单个 32×42）。
	scoreStr := fmt.Sprintf("%d", res.Score)
	totalW := float32(len(scoreStr))*32 - float32(len(scoreStr)-1)
	sx := valRight - totalW
	for i := 0; i < len(scoreStr); i++ {
		ch := scoreStr[i]
		if ch >= '0' && ch <= '9' {
			blit(fmt.Sprintf("r6/result/result_sc_%02d", int(ch-'0')), sx+float32(i)*31, py+76, 32, 42)
		}
	}

	// JUST（日文贴图 sc_ti_just_03）+ GREAT / GOOD / KEEP / MISS 数值。
	blit("r6/result/sc_ti_just_03", labLeft, py+126, 64, 32)
	txt(fmt.Sprintf("%d", res.Just), px+180, py+122, 170, 36, 22, 600, ink, 2)
	rows := []struct {
		val int
		y   float32
	}{
		{res.Great, py + 155},
		{res.Good, py + 185},
		{res.Keep, py + 214},
		{res.Miss, py + 242},
	}
	for _, r := range rows {
		txt(fmt.Sprintf("%d", r.val), px+180, r.y-4, 170, 34, 22, 600, ink, 2)
	}

	// JUST REFLEC（贴图 sc_ti_jr_03）→ "justReflec / just"。
	blit("r6/result/sc_ti_jr_03", labLeft-2, py+262, 124, 32)
	txt(fmt.Sprintf("%d", res.JustReflec), px+200, py+258, 100, 34, 22, 600, ink, 2)
	txt(fmt.Sprintf("%d", res.Just), px+300, py+258, 58, 34, 22, 600, ink, 2)

	// MAX COMBO → "maxCombo / 理論コンボ数"。
	txt(fmt.Sprintf("%d", res.MaxCombo), px+140, py+290, 122, 34, 22, 600, ink, 2)
	txt(fmt.Sprintf("%d", res.TheoryCombo), px+320, py+290, 38, 34, 22, 600, ink, 2)

	// ACHIEVEMENT RATE → 整数 + 两位小数（贴图预印小数点与 %）。
	arInt := res.ARBP / 100
	arFrac := res.ARBP % 100
	txt(fmt.Sprintf("%d", arInt), px+120, py+316, 189, 34, 22, 600, ink, 2)
	txt(fmt.Sprintf("%02d", arFrac), px+318, py+319, 60, 30, 18, 600, ink, 0)

	// RIGHT JUST COLLECTION：红侧 / 蓝侧 / 合計。
	jcRight := px + 546
	txt(fmt.Sprintf("%d / %d", res.RedJust, res.RedTotal), px+350, py+120, 196, 32, 21, 600, ink, 2)
	txt(fmt.Sprintf("%d / %d", res.BlueJust, res.BlueTotal), px+350, py+150, 196, 32, 21, 600, ink, 2)
	txt(fmt.Sprintf("%d / %d", res.RedJust+res.BlueJust, res.RedTotal+res.BlueTotal), px+560, py+150, 140, 32, 21, 600, ink, 2)
	_ = jcRight

	// SKILL POINTS / TOTAL SKILL POINTS（深色槽里米色字）。
	txt(fmt.Sprintf("%d", res.SkillPoint), px+560, py+194, 142, 30, 21, 700, cream, 2)
	txt(fmt.Sprintf("%d", res.TotalSkill), px+560, py+222, 142, 30, 21, 700, cream, 2)

	// 面板内 RANK 小图。
	blit(fmt.Sprintf("r6/result/result_rank_l_%02d", res.Rank), px+394, py+284, 140, 70)

	// ── 原版「次へ」按钮（原版贴图 240×90 + 文字贴图） ──
	blit("r6/result/main_decide_bt_base_sdw", 508, 1193, 232, 82)
	blit("r6/result/main_decide_bt_base", 504, 1188, 240, 90)
	blit("r6/result/main_decide_bt_text_00", 533, 1213, 176, 40)

	// 底部左侧判定统计（原版 screen_result.go y=1214/1244；通关线 % 与 CLEAR/FAILED/EXCELLENT）。
	clearWord := "FAILED"
	if res.Excellent {
		clearWord = "EXCELLENT"
	} else if res.Clear {
		clearWord = "CLEAR"
	}
	linePct := float64(demoRFClearThresholdBP(d.diff)) / 100.0
	txt(fmt.Sprintf("通关线 %.0f%%   %s", linePct, clearWord), 24, 1204, 500, 28, 18, 700, rgba(1, 1, 1, 0.95), 0)
	judgeStat := fmt.Sprintf("JUST %d  GREAT %d  GOOD %d  KEEP %d  MISS %d", res.Just, res.Great, res.Good, res.Keep, res.Miss)
	txt(judgeStat, 24, 1236, 560, 26, 16, 600, render.RGBA(0xdd, 0xe6, 0xf5, 0xff), 0)

	// 底部提示：原版结果页无声循环；编辑器演示用一行小字提示操作（不遮挡原版按钮）。
	backLabel := "返回编辑器"
	if a.selectUI != nil && a.selectUI.returnToSelect {
		backLabel = "返回选曲"
	}
	hint := "点击「次へ」/ Enter " + backLabel + "    R 再看一遍    Esc 退出"
	st := c.textStyle(15*u, 500, rgba(1, 1, 1, 0.88))
	st.Align = 1
	st.VAlign = 1
	c.text(hint, render.Rect{L: mx(24), T: my(1296), R: mx(744), B: my(1332)}, st)
}

// textShadow 在 (cx,cy) 处绘制带深色阴影的居中单行文字；align: 0 左 1 中 2 右。
func textShadow(c *canvas, s string, cx, cy, size float32, col render.Color, align int) {
	w := float32(600)
	x := cx - w/2
	if align == 0 {
		x = cx
	} else if align == 2 {
		x = cx - w
	}
	sh := c.textStyle(size, 700, rgba(0, 0, 0, 0.72))
	sh.Align = align
	sh.VAlign = 1
	c.text(s, render.Rect{L: x + 1.5, T: cy - size + 2, R: x + w + 1.5, B: cy + size + 2}, sh)
	fg := c.textStyle(size, 700, col)
	fg.Align = align
	fg.VAlign = 1
	c.text(s, render.Rect{L: x, T: cy - size, R: x + w, B: cy + size}, fg)
}
