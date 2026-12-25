package ui

import (
	"fmt"
	"math/rand"

	"rbeditor/internal/render"
)

// v3.61：悠久（6 代）演奏框体下方两个透明头像窗的官方角色卡头像（可随机）。
//
// 来源与几何（原版 gmframe_00.anim.json `gmframe` 场景，6 套框体 gmframe_00..05 窗口一致）：
//   - 官方图层 characard_s_you  ← 框体坐标 (102, 164)，characard_s_rival → (696, 164)，
//     均为 frame_down（顶部 y=1128）子精灵坐标，贴图 characard_s_000..085（162×232）。
//   - frame_down 的透明头像窗实测：左窗 (32,119)-(172,209)（140×90，中心 102,164），
//     右窗 (626,119)-(766,209)（140×90，中心 696,164）；官方即把 162×232 角色卡按中心对齐放在
//     窗后、由框体裁出中间的 140×90 头像区域。
//   - 每次进入演示 / 重新开始随机抽两张不同角色卡（YOU 左、RIVAL 右），切换难度 / 皮肤 / 框体不变。

const (
	demoRFAvatarCount     = 86 // characard_s_000..085（998/999 为 EMPTY 占位卡，不参与随机）
	demoRFAvatarCardW     = 162.0
	demoRFAvatarCardH     = 232.0
	demoRFAvatarWinW      = 140.0
	demoRFAvatarWinH      = 90.0
	demoRFAvatarYouCX     = 102.0
	demoRFAvatarRivalCX   = 696.0
	demoRFAvatarCY        = 164.0 // frame_down 子精灵坐标中心 y（全局 y = 1128 + 164 = 1292）
	demoRFFrameDownTop    = 1128.0
	demoRFAvatarCardOffY  = 116.0 // 232/2：162×232 卡中心对齐 (cx,164) 时的顶部偏移
	demoRFAvatarWinOffY   = 45.0  // 90/2
	demoRFAvatarCardHalfW = 81.0  // 162/2
	demoRFAvatarWinHalfW  = 70.0  // 140/2
)

// demoAvatarCardNorm 把头像索引规整到 0..85。
func demoAvatarCardNorm(i int) int {
	i %= demoRFAvatarCount
	if i < 0 {
		i += demoRFAvatarCount
	}
	return i
}

// demoAvatarCardAsset 返回渲染器图片键（chara/characard_s_NNN，图片键不含 .png 后缀）。
func demoAvatarCardAsset(i int) string {
	return fmt.Sprintf("chara/characard_s_%03d", demoAvatarCardNorm(i))
}

// demoAvatarPickPair 随机抽 YOU / RIVAL 两张不同的角色卡（intn 便于测试注入确定性随机源）。
func demoAvatarPickPair(intn func(int) int) (you, rival int) {
	if intn == nil {
		intn = rand.Intn
	}
	you = intn(demoRFAvatarCount)
	rival = intn(demoRFAvatarCount - 1)
	if rival >= you {
		rival++
	}
	return you, rival
}

// pickDemoAvatars 进入演示 / 重新开始时随机 YOU、RIVAL 头像（v3.65 起同时生成/读取玩家与对手资料：
// 默认随机店铺名 + 名字；根目录 player.txt 可固定，见 demo_rf_profile6.go）。
func (a *App) pickDemoAvatars() {
	if a == nil {
		return
	}
	a.applyDemoProfile()
}

// demoRFAvatarRects 返回头像窗裁剪矩形与角色卡绘制矩形（均为屏幕像素，框体坐标 × unit）。
func demoRFAvatarRects(ox, oy, unit, cx float64) (clip, card render.Rect) {
	winTop := demoRFFrameDownTop + demoRFAvatarCY - demoRFAvatarWinOffY
	clip = render.Rect{
		L: float32(ox + (cx-demoRFAvatarWinHalfW)*unit),
		T: float32(oy + winTop*unit),
		R: float32(ox + (cx+demoRFAvatarWinHalfW)*unit),
		B: float32(oy + (winTop+demoRFAvatarWinH)*unit),
	}
	cardTop := demoRFFrameDownTop + demoRFAvatarCY - demoRFAvatarCardOffY
	card = render.Rect{
		L: float32(ox + (cx-demoRFAvatarCardHalfW)*unit),
		T: float32(oy + cardTop*unit),
		R: float32(ox + (cx+demoRFAvatarCardHalfW)*unit),
		B: float32(oy + (cardTop+demoRFAvatarCardH)*unit),
	}
	return clip, card
}

// drawDemoRfAvatars6 在绘制 frame_down 之前把 YOU（左窗）与 RIVAL（右窗）角色卡头像裁进窗口；
// 随后 frame_down 盖在上面，透明窗即露出头像（官方同样把 characard 槽放在 frame_down 之下）。
func (a *App) drawDemoRfAvatars6(c *canvas, ox, oy, unit float64) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.isReflesia() {
		return
	}
	pairs := [2]struct {
		cx  float64
		idx int
	}{
		{demoRFAvatarYouCX, a.demoAvatarYou},
		{demoRFAvatarRivalCX, a.demoAvatarRival},
	}
	for _, p := range pairs {
		asset := demoAvatarCardAsset(p.idx)
		if !c.r.HasImage(asset) {
			continue
		}
		clip, card := demoRFAvatarRects(ox, oy, unit, p.cx)
		c.r.PushClip(clip)
		c.r.DrawImage(asset, card)
		c.r.PopClip()
	}
}
