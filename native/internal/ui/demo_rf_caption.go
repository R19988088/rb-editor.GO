package ui

import (
	"rbeditor/internal/chart"
)

// v3.51：悠久（6 代）官方判定字 caption 动画（RecollectBeat rbrender/animation.rs 的
// JudgeJust/JudgeGreat/JudgeGood/JudgeKeep/JudgeMiss 角色 → gmparts.anim.json 的
// judge_just/judge_great/judge_good/judge_keep/judge_miss 场景，60fps、60 帧循环）。
//
// 帧数据由 dump_scene 直接从 gmparts.anim.json 导出，坐标为官方 768×1360 逻辑像素，
// 相对场景中心（clip 194×84 的中心 (97,42)）：
//   - judge_just：16 帧入场（主字 + 加法残影，贴图 judge_just_00..03 每 2 帧轮换，整体自 0.60
//     放大到 1.10 再回落到 0.99，残影放大到 1.40 同时 alpha 0.796→0）；之后主字停在 0.99、
//     贴图按帧继续每 2 帧轮换（残影 alpha=0 不再可见）；
//   - judge_great：仅纵向缩放 0→0.24→0.48→0.72→0.96→1.20→1.10 后保持；
//   - judge_good / judge_keep：纵向缩放 0→0.20→0.40→0.60→0.80 后保持；
//   - judge_miss：alpha 25/255→83/255→139/255→197/255→1，同时纵向 dy −10→−7.5→−5→−2.5→0 后保持。
//
// 官方字幕存活 30 帧（rbviewer-core playback/scene.rs：frame − event.frame < 30），
// 落点按列 [192,384,576]（TOP 列 [128,384,640]）：
//   1P 普通 y=判定线 1098−70=1028；1P TOP y=上排落点 871−70=801；
//   2P 普通 y=判定线 204+80=284；2P TOP y=上排落点 431+80=511（TOP MISS 归普通列）。

const (
	// demoRFCaptionLife 是官方判定字字幕存活帧数（60fps，30 帧 = 0.5s）。
	demoRFCaptionLife = 30
	// demoFxLifeFrames 是 demoFxLife（34/60 s）换算成 60fps 帧数，用来把进度 p 还原成帧号。
	demoFxLifeFrames = 34.0
)

// 判定字场景编号（与 demo_rf_caption.go 的表一一对应）。
const (
	demoRFCapJust = iota
	demoRFCapGreat
	demoRFCapGood
	demoRFCapKeep
	demoRFCapMiss
)

// demoRFCaptionQuad 是字幕场景某一帧里的一个绘制矩形。
type demoRFCaptionQuad struct {
	name  string // 贴图名后缀："just_00" / "great" / "good" / "keep" / "miss"
	x, y  float32
	w, h  float32
	alpha float32
	add   bool // 加法混合（残影）
}

// demoRFCaptionJustStart 是 judge_just 场景第 0..15 帧（主字 + 加法残影）的官方数据。
var demoRFCaptionJustStart = [16][2]demoRFCaptionQuad{
	{{"just_00", -27.60, -7.00, 55.20, 24.00, 1.000, false}, {"just_00", -27.60, -7.00, 55.20, 24.00, 0.796, true}},
	{{"just_00", -33.30, -9.50, 66.60, 29.00, 1.000, false}, {"just_00", -33.30, -9.50, 66.60, 29.00, 0.745, true}},
	{{"just_01", -39.10, -12.00, 78.20, 34.00, 1.000, false}, {"just_01", -39.10, -12.00, 78.20, 34.00, 0.690, true}},
	{{"just_01", -44.80, -14.50, 89.60, 39.00, 1.000, false}, {"just_01", -44.80, -14.50, 89.60, 39.00, 0.635, true}},
	{{"just_02", -50.60, -17.00, 101.20, 44.00, 1.000, false}, {"just_02", -50.60, -17.00, 101.20, 44.00, 0.584, true}},
	{{"just_02", -49.40, -16.50, 98.80, 43.00, 1.000, false}, {"just_02", -53.60, -18.30, 107.20, 46.60, 0.529, true}},
	{{"just_03", -48.30, -16.00, 96.60, 42.00, 1.000, false}, {"just_03", -56.70, -19.60, 113.40, 49.20, 0.478, true}},
	{{"just_03", -47.10, -15.50, 94.20, 41.00, 1.000, false}, {"just_03", -59.80, -21.00, 119.60, 52.00, 0.427, true}},
	{{"just_00", -47.10, -15.50, 94.20, 41.00, 1.000, false}, {"just_00", -60.40, -21.20, 120.80, 52.40, 0.373, true}},
	{{"just_00", -44.80, -14.50, 89.60, 39.00, 1.000, false}, {"just_00", -60.90, -21.50, 121.80, 53.00, 0.318, true}},
	{{"just_01", -43.70, -14.00, 87.40, 38.00, 1.000, false}, {"just_01", -61.50, -21.70, 123.00, 53.40, 0.267, true}},
	{{"just_01", -44.20, -14.20, 88.40, 38.40, 1.000, false}, {"just_01", -62.10, -22.00, 124.20, 54.00, 0.212, true}},
	{{"just_02", -44.60, -14.40, 89.20, 38.80, 1.000, false}, {"just_02", -62.70, -22.20, 125.40, 54.40, 0.157, true}},
	{{"just_02", -45.10, -14.60, 90.20, 39.20, 1.000, false}, {"just_02", -63.20, -22.50, 126.40, 55.00, 0.106, true}},
	{{"just_03", -45.50, -14.80, 91.00, 39.60, 1.000, false}, {"just_03", -63.80, -22.70, 127.60, 55.40, 0.051, true}},
	{{"just_03", -45.50, -14.80, 91.00, 39.60, 1.000, false}, {"just_03", -64.40, -23.00, 128.80, 56.00, 0.000, true}},
}

// demoRFCaptionJustSteady 是 judge_just 第 16 帧起的稳定态几何（缩放 0.99，残影已归零）。
var demoRFCaptionJustSteady = demoRFCaptionQuad{name: "just_00", x: -45.50, y: -14.80, w: 91.00, h: 39.60, alpha: 1}

// demoRFCaptionJustNames 是 judge_just 稳定态每 2 帧轮换的贴图后缀。
var demoRFCaptionJustNames = [4]string{"just_00", "just_01", "just_02", "just_03"}

// 纵向缩放入场曲线（judge_great / judge_good / judge_keep）。
var (
	demoRFCaptionGreatScale = [7]float32{0, 0.24, 0.48, 0.72, 0.96, 1.2, 1.1}
	demoRFCaptionGoodScale  = [5]float32{0, 0.2, 0.4, 0.6, 0.8}
)

// judge_miss 入场：alpha 与纵向偏移（官方通道值 25/83/139/197/255，dy −10→0）。
var (
	demoRFCaptionMissAlpha = [5]float32{0.098, 0.325, 0.545, 0.773, 1}
	demoRFCaptionMissDY    = [5]float32{-10, -7.5, -5, -2.5, 0}
)

// demoRFCaptionGrade 返回一次判定对应的官方 caption 场景编号。
func demoRFCaptionGrade(f demoFx) int {
	if f.judge == demoJudgeMiss {
		return demoRFCapMiss
	}
	if f.keep && f.judge == demoJudgeJust {
		return demoRFCapKeep
	}
	switch f.judge {
	case demoJudgeGreat:
		return demoRFCapGreat
	case demoJudgeGood:
		return demoRFCapGood
	default:
		return demoRFCapJust
	}
}

// demoRFCaptionQuads 按官方场景返回 60fps 第 frame 帧要画的 1~2 个矩形（相对字幕锚点，官方逻辑像素）。
func demoRFCaptionQuads(grade, frame int, out *[2]demoRFCaptionQuad) int {
	if frame < 0 {
		frame = 0
	}
	switch grade {
	case demoRFCapJust:
		if frame < len(demoRFCaptionJustStart) {
			out[0] = demoRFCaptionJustStart[frame][0]
			out[1] = demoRFCaptionJustStart[frame][1]
			return 2
		}
		q := demoRFCaptionJustSteady
		q.name = demoRFCaptionJustNames[((frame-16)/2)%len(demoRFCaptionJustNames)]
		out[0] = q
		return 1
	case demoRFCapGreat:
		sy := float32(1.1)
		if frame < len(demoRFCaptionGreatScale) {
			sy = demoRFCaptionGreatScale[frame]
		}
		h := 32 * sy
		out[0] = demoRFCaptionQuad{name: "great", x: -62, y: -h / 2, w: 124, h: h, alpha: 1}
		return 1
	case demoRFCapGood, demoRFCapKeep:
		sy := float32(0.8)
		if frame < len(demoRFCaptionGoodScale) {
			sy = demoRFCaptionGoodScale[frame]
		}
		h := 32 * sy
		q := demoRFCaptionQuad{name: "good", x: -58, y: -h / 2, w: 116, h: h, alpha: 1}
		if grade == demoRFCapKeep {
			q.name, q.x, q.w = "keep", -48, 96
		}
		out[0] = q
		return 1
	case demoRFCapMiss:
		a, dy := float32(1), float32(0)
		if frame < len(demoRFCaptionMissAlpha) {
			a, dy = demoRFCaptionMissAlpha[frame], demoRFCaptionMissDY[frame]
		}
		out[0] = demoRFCaptionQuad{name: "miss", x: -46, y: -16 + dy, w: 92, h: 32, alpha: a}
		return 1
	}
	return 0
}

// demoRFCaptionAnchor 是官方 SceneCaption::arcade_position（768×1360 逻辑坐标）：
// 列 x=[192,384,576]，TOP x=[128,384,640]；1P y=判定线−70（TOP 上排落点−70），
// 2P（upper）y=判定线+80（TOP 上排落点+80）。TOP MISS 归普通列/普通行。
func demoRFCaptionAnchor(L demoLayout, f demoFx) (float32, float32) {
	col := int(f.x * 3)
	if col < 0 {
		col = 0
	}
	if col > 2 {
		col = 2
	}
	top := f.top && f.judge != demoJudgeMiss
	upper := L.twoPlayer && f.side == chart.SideBlue
	xs := [3]float32{192, 384, 576}
	if top {
		xs = [3]float32{128, 384, 640}
	}
	x := xs[col]
	var y float32
	switch {
	case upper && top:
		y = 431 + 80
	case upper:
		y = 204 + 80
	case top:
		y = 871 - 70
	default:
		y = 1098 - 70
	}
	return x, y
}

// drawDemoRfCaption6 以悠久 6 代官方 caption 动画绘制判定字；frame 为 60fps 帧号。
// 返回 true 表示本次判定字已处理（含超出 30 帧字幕寿命后不再绘制）。
func (a *App) drawDemoRfCaption6(c *canvas, L demoLayout, f demoFx, frame int) bool {
	if c == nil || c.r == nil || f.jreflec {
		return false
	}
	if frame >= demoRFCaptionLife {
		return true
	}
	grade := demoRFCaptionGrade(f)
	var quads [2]demoRFCaptionQuad
	n := demoRFCaptionQuads(grade, frame, &quads)
	if n == 0 {
		return false
	}
	v := L.view(f.side)
	h := demoRfHud6{ox: float64(v.boxL), oy: float64(v.boxT), s: float64(v.rfUnit())}
	ax, ay := demoRFCaptionAnchor(L, f)
	drawn := false
	for i := 0; i < n; i++ {
		q := quads[i]
		if q.alpha <= 0 || q.w <= 0 || q.h <= 0 {
			continue
		}
		asset := "rf/judge_" + q.name
		if !c.r.HasImage(asset) {
			continue
		}
		rc := rect(h.x(float64(ax+q.x)), h.y(float64(ay+q.y)), q.w*float32(h.s), q.h*float32(h.s))
		if q.add {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity(asset, rc, q.alpha)
			c.r.SetAdditive(false)
		} else if q.alpha < 0.999 {
			c.r.DrawImageOpacity(asset, rc, q.alpha)
		} else {
			c.r.DrawImage(asset, rc)
		}
		drawn = true
	}
	return drawn
}
