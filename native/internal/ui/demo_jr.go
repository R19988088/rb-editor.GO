package ui

import (
	"fmt"
	"math"
	"sort"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
	"rbeditor/internal/render"
)

// JustReflec（金色加分音符）自动演奏表现：v3.11 按 libandroid_platform.so v1.2.0 反推落地；
// v3.21 按 buildSceneSnapshot 的 +0x78/+0x79/+0x70 精确条件收紧渲染。
//
// .so 事实（so_decompiled_v120.c）：
//   - LiveNote+0x78 = isJustReflec（谱面金色加分音符标志）；
//   - 未发射的金色加分音符（+0x78==1、+0x79==0）只画自身球体：非纵向 goldPuck(10) /
//     纵向 verticalGoldPuck(22)（72607–72621），**没有任何独立方向/光弧素材**
//     （jrAttack/jrSparkle 在 71972 只在 +0x79==1 时发射）；
//   - 命中并成功发射后，launchJrChildren（70713）给 prepareRebounds 选中的主球置 +0x79=1；
//     该主球在 buildSceneSnapshot 71972–72097 额外发射 jrAttack(11)（半径 = 球半径 ×1.875，
//     朝向 = 折返轨迹切线 atan2(scaleY*dy, scaleX*dx)）与 jrSparkle(20)（60Hz 步进、
//     444444µs 生命窗口、沿主球折返轨迹的过去位置抖 ±球半径、尺寸 0.42+0.14·rand≤0.56、
//     变体 hash%3、alpha=0.8×(1−age/444444)）；
//   - 主球/顺链子球（+0x70=1，但 +0x79 只有主球=1）的球体本身走普通音符绘制分支
//     （72583–72621）：按该子音符自己的 +0x78 选 goldPuck(10) 或 normalPuck(8)，
//     按 +0x7c 选 verticalGoldPuck(22) 或 verticalPuck(21)；顺链子球没有 jrAttack/jrSparkle。
//
// 命中瞬间（launchJrChildren / spawnChildren / launchAutoJr）：玩家左右横滑金色音符把它甩出去，
// 随后生成 “Jr 子球” 沿场地两侧折返墙 lane=±2 飞向对方判定线。v3.17 按 .so
// JudgeEngine::prepareRebounds + launchJrChildren + FoldedFlight 逐式还原：
//   - 子球不是演示随手造的：装载谱面时 prepareRebounds 会为每个 isJustReflec 父音符在对方半场
//     未来音符里挑一个“反弹子音符”（见 assignJrRebounds 的完整筛选/误差最小公式）；
//   - 命中时 launchJrChildren 把该子音符的 +0x70 置 1；v3.23 按反汇编 a5b98/a5d7c 修正起点：
//     对**主球子音符自己的原轨迹**在父命中时刻采样 `unclampedPositionAt(child+0xd0, child+0x90, launchTime)`，
//     x 夹 [curve,1−curve]、y 夹 [0,0.5]，再因对方半场 180° 翻转 → 攻方视角起点 (1−x, 1−y)；
//     同次发射的顺链后继球共享这个起点，`+0x68`=当前命中时刻，而 `+0xb8(endUs)` 保持子音符自己的
//     谱面命中时间 → **飞行时长 = 子音符命中时刻 − 父命中时刻**，不是手写常数；
//     随后沿 child+0x160 把同链组的后续音符一起发射；
//   - 子球属于对方半场、渲染 180° 翻转，所以攻方视角下终点 x=1−子音符落点 x；
//   - FoldedFlight::unclampedPositionAt：y(t)=yStart+(yEnd−yStart)·u，x 沿 u0→u1(+lane±2) 线性插值后
//     做 2 周期三角折返 —— x/y 的进度 u 都是时间线性（匀速率，无幂次加速）。
// 演示模式按同一套 prepareRebounds 规则从当前谱面音符里选出真实子音符；若没有合格候选（None），
// 按 .so 行为只保留横滑而不生成攻击球。

const (
	// 场景元素参数（buildSceneSnapshot JR 块）
	demoJrAttackScale    = 1.875 // 半径 = 音符半径 × 1.875
	demoJrTailCourtUnits = 79.42 // jrAttack 越过判定线后的最大飞行量（court 单位，.rodata 0x123ed8）
	demoJrSparkleStepMS  = 16.667
	demoJrSparkleLifeMS  = 444.444
	demoJrSparkleBase    = 0.42 // .rodata 0x123e08
	demoJrSparkleSpan    = 0.14 // .rodata 0x124060
	demoJrSparkleMax     = 0.56 // .rodata 0x1240d8
	demoJrSparkleAlpha   = 0.8  // .rodata 0x124170
	demoJrFadeInMS       = 160.0

	// 横滑 + 攻击球时间线（秒，动画时钟 animT）
	demoJrSlideDur    = 0.20 // 金色音符沿判定线横滑（命中表现）
	demoJrSlideDist   = 0.22 // 横滑距离（court x）
	demoJrImpactDur   = 0.28 // 对方判定线命中星爆
	demoJrBallLaneMag = 2    // .so launchJrChildren: 普通子音符 lane=±2（两次折返撞墙）
	demoJrBallStartY  = 0.5  // 旧数据/单元测试缺 b.startY 时的兼容起点（球网中线）；真实子球用 launchJrChildren 采样值

	// .so prepareRebounds: candidate.time > 父 +0x130 + 0x255a9（0x255a9=153001µs，正好越过 ±102ms 漏键窗）
	demoJrReboundMinGapUs = 153001
)

// demoJrBallSpec 是从 .so prepareRebounds 选出的那颗反弹子音符对应的攻击球：
//   - dur = (子音符谱面命中 µs − 父 JustReflec 命中 µs)，即 launchJrChildren→prepareTrajectory 的
//     endUs − startUs，原样来自谱面，不做任何常数近似；
//   - targetX/targetY 是子音符在攻方视角（对方半场 180° 翻转后）的落点。
type demoJrBallSpec struct {
	dur     float64
	targetX float64
	targetY float64
	// v3.20：.so launchJrChildren 逐球起点的细节（0 值表示沿用旧口径，兼容测试/旧数据）：
	//   - startX：该球自己的起点 x（攻方视角，.so 子音符 +0x58）；顺链子球不是父命中点，
	//     而是“该子音符自身原轨迹在父命中时刻的 x”（launchJrChildren 的 local_90，夹 [c,1−c]）；
	//   - laneMag / laneFixed：.so local_94 折返 lane。普通子音符 ±2；long/top 子音符 ±1
	//     （lane==0 固定 −1、lane==2 固定 +1，其余按奇偶）；laneFixed 为 0 时符号跟随 f.dir。
	//     注意 .so 子音符在对方半场会 180° 翻转，攻方视角看到的折返方向取反，所以 lane0→+1、lane2→−1。
	// v3.23：launchJrChildren a5b98 / a5d7c 起点是**主球（被选中子音符）自己的原轨迹**在父命中时刻
	// 的位置：x 夹 [c,1−c]、y 夹 [0,0.5]，再因对方半场 180° 翻转成攻方视角 (1−x, 1−y)。
	// 同一次发射的顺链后继球共享同一个起点（decomp local_90/dStack_88 固定），终点/时长各自取自身。
	startX    float64
	startY    float64
	laneMag   int
	laneFixed int
	// v3.21：按 .so buildSceneSnapshot 的球体/光弧条件逐球记录：
	//   - gold：该反弹子音符自己 +0x78==1（JustReflec）→ 球体用 goldPuck(10)，否则 normalPuck(8)；
	//   - vert：该子音符 +0x7c!=0 → 纵向球体 verticalGoldPuck(22)/verticalPuck(21)；
	//   - primary：launchJrChildren 70713 置 +0x79=1 的仅主球（順链后继只置 +0x70=1）→
	//     只有主球发射 jrAttack(11)+jrSparkle(20)，顺链子球只有普通球体。
	gold     bool
	vert     bool
	straight bool // .so prepareTrajectory 9e7b0：+0x7c==1（纵向/滑动）→ lane=0 且 x0=x1，直落不折返
	primary  bool
}

// demoJrFx 是一次 JustReflec 命中触发的横滑 + 攻击球表现（属于 demoState，随 seek/pause/restart 清理）。
type demoJrFx struct {
	t0     float64 // 命中时的 animT（秒）
	hitMS  float64 // 命中时的谱面时间（ms），v3.20：用于把 animT 后的时刻换回轨迹切线
	x, y   float64 // 金色音符命中点（court，攻击方视角/父音符侧视角）
	startX float64 // 攻击球起点 x（攻方视角 = 1 − 父命中 x，.so 子球属对方半场 180° 翻转）
	side   chart.Side
	dir    int // 横滑/折返方向 -1/+1
	seed   uint32
	// v3.20：父音符轨迹副本。命中后 jrAttack 的拱顶不是固定水平，而是按 .so
	// buildSceneSnapshot（0xa7720 起）用 FoldedFlight::unclampedPositionAt(now) 与 (now+1)
	// 的坐标差 atan2 得到的轨迹切线朝向；折返音符撞墙后切线角度也会跟着翻。
	head  demoTraj
	balls []demoJrBallSpec // .so prepareRebounds/launchJrChildren 真实子球（可为空=无合格候选）
}

// life 返回本次命中表现的总时长（秒）：最后一个球到达对方判定线 + 星爆结束即清理。
func (f *demoJrFx) life() float64 {
	end := demoJrSlideDur
	for _, b := range f.balls {
		if e := b.dur + demoJrImpactDur; e > end {
			end = e
		}
	}
	return end + 0.02
}

func demoJrHash(seed uint32, step int64) uint64 {
	x := (uint64(step) ^ (uint64(seed) << 32)) + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// demoJrAttackEndMS 是 jrAttack 光弧持续到的谱面毫秒：越过判定线 79.42/runway 为止
// （对应 .so：hitUs + (t_y(1+79.42/runway)−hitUs)·...，普通音符 yEnd=1）。
func demoJrAttackEndMS(o *demoObj) float64 {
	if o == nil {
		return 0
	}
	tr := &o.head
	if tr.hit <= tr.start || tr.yEnd <= demoYStart {
		return tr.hit
	}
	over := demoJrTailCourtUnits / demoRunway
	tailK := 1 + over/(tr.yEnd-demoYStart)
	return tr.hit + (tailK-1)*(tr.hit-tr.start)
}

// posAtExactK 是展开进度 k 处的位置（不夹端点，允许 k>1 让音符越过判定线继续飞，供 jrAttack 尾段用）。
func (t *demoTraj) posAtExactK(k float64) (x, y float64) {
	if t.hit <= t.start {
		return demoClamp(t.x1, t.c, 1-t.c), t.yEnd
	}
	u := t.u0 + (t.u1-t.u0)*k
	return t.c + t.p*demoFold(u), demoYStart + (t.yEnd-demoYStart)*k
}

// demoJrArcDeg 把屏幕速度方向换成 jrAttack 贴图的旋转角（屏幕顺时针，度）。
// v3.22 修正方向：.so shader 对 jrAttack(11) 的轴变换是 axis=(-axis.y, axis.x)，
// gameskin.Effect(JrAttack) 已按同一变换把原图（尖朝上）烘焙成「拱顶尖端朝 +x（右）」；
// 因此旋转角就是速度方向 atan2(dy,dx)，**不能再 +90°**（旧版 +90° 会让红方飞行球尖端
// 偏到运动方向右侧 90°、视觉上像朝后；尖的方向必须与轨迹切线完全一致）。
func demoJrArcDeg(dx, dy float32) float32 {
	if math.Hypot(float64(dx), float64(dy)) < 1e-5 {
		return 0
	}
	return float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
}

// demoJrTrajTangentDeg 复刻 .so buildSceneSnapshot 对 jrAttack(11) 的朝向计算：
//   - 取轨迹在 atMS 与 atMS+1µs 处的未夹端点屏幕坐标（折返后也会跟着反向）；
//   - atan2(vp.scaleY*dy, vp.scaleX*dx) 换成屏幕坐标差后就是 atan2(sy2−sy, sx2−sx)；
//   - 烘焙后的 jrAttack 尖端沿 +x，因此旋转角直接等于屏幕切线角（demoJrArcDeg 不再 +90°）。
//
// v3.20 起命中横滑阶段的 jrAttack 也走这里，不再写死水平方向（demoJrArcDeg(dx,0)）。
func demoJrTrajTangentDeg(tr *demoTraj, atMS float64, v demoCourtView) float32 {
	if tr == nil || tr.hit <= tr.start {
		return 0
	}
	k := tr.kAt(atMS)
	x, y := tr.posAtExactK(k)
	x2, y2 := tr.posAtExactK(k + 0.012)
	sx, sy := v.pt(x, y)
	sx2, sy2 := v.pt(x2, y2)
	return demoJrArcDeg(sx2-sx, sy2-sy)
}

// demoJrXAtMS 是 .so FoldedFlight::unclampedPositionAt 对**原始（未发射）轨迹**在 atMS 时的 x：
//   - atMS ≤ start：夹在 [c,1−c] 的 x0（还没起飞，停在起点）；
//   - atMS ≥ hit：夹在 [c,1−c] 的 x1（到线后停在落点）；
//   - 中间：沿折返轨迹插值（fold 后天然落在 [c,1−c]）。
//
// launchJrChildren 顺链发射 +0x160 后继子球时，新起点 +0x58 取的就是这个值（local_90），
// 而不是父音符的命中 x——那只是第一颗被选中子球的起点。
func demoJrXAtMS(tr *demoTraj, atMS float64) float64 {
	if tr == nil || tr.hit <= tr.start {
		return demoClamp(tr.x1, tr.c, 1-tr.c)
	}
	if atMS <= tr.start {
		return demoClamp(tr.x0, tr.c, 1-tr.c)
	}
	if atMS >= tr.hit {
		return demoClamp(tr.x1, tr.c, 1-tr.c)
	}
	x, _ := tr.posAtExactK(tr.kAt(atMS))
	return demoClamp(x, tr.c, 1-tr.c)
}

// demoJrChildLane 复刻 .so launchJrChildren 0x1a5bd8–0x1a5c08 的子球折返 lane 规则（local_94）：
//   - 普通子音符 (kind 0)：iVar4=2，按调用方奇偶取 ±2；
//   - long (kind 1) / top (kind 2)：读子音符 +0x84 lane：0→−1、2→+1，其余按奇偶取 ±1。
//
// 返回 (laneMag, laneFixed)，laneFixed 是**攻方视角**下的固定值（.so 子球在对方半场 180° 翻转，
// 折返 x 方向取反：local −1 → 攻方 +1，local +1 → 攻方 −1）；laneFixed==0 表示符号跟 f.dir。
func demoJrChildLane(o *demoObj) (laneMag, laneFixed int) {
	if o == nil {
		return demoJrBallLaneMag, 0
	}
	// .so a5bac–a5c08：
	//   kind==0（普通）：一律按方向位取 ±2；
	//   kind==1（LONG）：lane<0 仍按方向位取 ±2；lane=0→-1、lane=2→+1；lane=1→按方向位 ±1；
	//   kind==2（TOP）：不走 lane<0 的 ±2 分支：lane=0→-1、lane=2→+1，其余（1/负数）按方向位 ±1。
	if o.kind == demoObjLong {
		if o.lane < 0 {
			return demoJrBallLaneMag, 0
		}
	} else if o.kind != demoObjNote || !o.top {
		return demoJrBallLaneMag, 0
	}
	switch o.lane {
	case 0:
		return 1, 1
	case 2:
		return 1, -1
	default:
		return 1, 0
	}
}

// demoJrBallFoldLane 返回某颗攻击球在攻方视角的折返 lane：优先用 .so launchJrChildren 逐球 lane，
// 旧数据（laneMag==0）回落到普通子音符 ±2。
func demoJrBallFoldLane(b demoJrBallSpec, dir int) int {
	if b.laneMag <= 0 {
		return demoJrBallLaneMag * dir
	}
	if b.laneFixed != 0 {
		return b.laneFixed
	}
	return b.laneMag * dir
}

// demoJrSlideX 返回横滑阶段 court.x：沿命中点向 dir 方向滑出 demoJrSlideDist，ease-out 收敛并夹在墙内。
func demoJrSlideX(f demoJrFx, age float64) float64 {
	u := demoClamp(age/demoJrSlideDur, 0, 1)
	e := 1 - math.Pow(1-u, 2.4)
	return demoClamp(f.x+float64(f.dir)*demoJrSlideDist*e, demoCurve, 1-demoCurve)
}

// demoJrBallPos 返回某颗攻击球在 age 秒时的位置（攻击方 court 坐标，.so FoldedFlight 逐式还原）：
//   - u = age / b.dur，dur 来自 .so 子音符命中时间差；y = startY+(targetY−startY)·u，时间线性；
//   - x 复刻 FoldedFlight lane=±2 折返：x0=该球起点（b.startX，缺省 1−父命中 x，夹 [curve,1−curve]；
//     v3.23 起来自主球子音符原轨迹在父命中时刻的采样再 180° 翻转），x1=子音符落点（攻方视角），
//     归一化后 u1 += lane 再按 2 周期三角波折返，整段 |dx/du| 恒定。
func demoJrBallPos(f demoJrFx, b demoJrBallSpec, age float64) (x, y float64, ok bool, frac float64) {
	if b.dur <= 0 || age < 0 || age > b.dur {
		return 0, 0, false, 0
	}
	u := age / b.dur
	c := demoCurve
	span := 1 - 2*c
	x0 := f.startX
	if b.startX != 0 {
		x0 = b.startX
	}
	x0 = demoClamp(x0, c, 1-c)
	x1 := demoClamp(b.targetX, c, 1-c)
	if b.straight {
		// prepareTrajectory 9e7b8：lane=0 且 x0=x1，x 恒为落点，仅 y 线性到线。
		x = x1
	} else {
		u0 := demoClamp((x0-c)/span, 0, 1)
		u1 := demoClamp((x1-c)/span, 0, 1)
		lane := demoJrBallFoldLane(b, f.dir)
		if lane&1 != 0 {
			u1 = 1 - u1
		}
		u1 += float64(lane)
		x = c + span*demoFold(u0+(u1-u0)*u)
	}
	startY := demoJrBallStartY
	if b.startY != 0 {
		startY = b.startY
	}
	y = startY + (b.targetY-startY)*u
	return x, y, true, u
}

// ── .so prepareRebounds / launchJrChildren 子球筛选与生成 ─────────────────────────

// demoJrLowerUs / demoJrUpperUs 复刻 .so prepareRebounds 0x19af0x 的整数上下界（单位 µs）：
//
//	lo = (F/100)*65  + (F%100)*65/100
//	hi = (F/100)*165 + (F%100)*165/100
//
// 即 0.65·F 与 1.65·F（F = 子音符自己的 computeFlightDurationUs(flightRatio)）。
func demoJrLowerUs(f int64) int64 { return (f/100)*65 + ((f%100)*65)/100 }
func demoJrUpperUs(f int64) int64 { return (f/100)*165 + ((f%100)*165)/100 }

// demoJrBreakUs 复刻 prepareRebounds 0x19ae9x 的扫描上限：Δ > floor(1.65·maxF) 即 break
// （.so 写法：(maxF/100)*0xa5 + (((maxF%100)*0xa5)>>2 & 0x3fff)/0x19）。
func demoJrBreakUs(f int64) int64 {
	return (f/100)*165 + (((f%100)*165)>>2&0x3fff)/25
}

// .so JudgeEngine 装载循环 0x1994d0–0x199544 的 +0x160 顺链构建规则（v3.24）：
//   - 同 chainGroupId（+0x88>0）按音符顺序处理，哈希表里保存组内“上一个”音符（无论上一次是否连成）；
//   - 上一音符 kind==1（LONG）→ 永不连；
//   - 上一 kind==2（TOP）→ 只连 cur kind==2（TOP）或 cur kind==1 且 lane<0；
//   - 上一 kind==0（普通）→ 连 cur kind==0 / cur kind==3..5 / cur kind==1 且 lane>=0；不连 cur TOP；
//   - 另需 cur.hitUs > prev.hitUs 且 |prev.x1 − cur.x1| <= 0.04（.rodata 0x23f88 = 0x3fa47ae147b0476e）。
//
// launchJrChildren 只沿 main child 的 +0x160 指针一路往下发射，因此顺链子球数量由这张 next 表决定。
func demoJrChainLinks(d *demoState, chains [][]string) map[int]int {
	links := make(map[int]int)
	if d == nil || len(chains) == 0 {
		return links
	}
	idxByID := make(map[string]int, len(d.notes))
	for i := range d.notes {
		if _, ok := idxByID[d.notes[i].id]; !ok {
			idxByID[d.notes[i].id] = i
		}
	}
	kindOf := func(o *demoObj) int {
		if o == nil {
			return 0
		}
		switch o.kind {
		case demoObjLong:
			return 1
		case demoObjNote:
			if o.top {
				return 2
			}
			return 0
		default:
			return 3
		}
	}
	for _, g := range chains {
		seq := make([]int, 0, len(g))
		for _, id := range g {
			if ni, ok := idxByID[id]; ok {
				seq = append(seq, ni)
			}
		}
		sort.SliceStable(seq, func(a, b int) bool {
			ta, tb := d.notes[seq[a]].hitT, d.notes[seq[b]].hitT
			if ta != tb {
				return ta < tb
			}
			return seq[a] < seq[b]
		})
		prev := -1
		for _, ci := range seq {
			if prev >= 0 {
				p, c := &d.notes[prev], &d.notes[ci]
				pk, ck := kindOf(p), kindOf(c)
				ok := true
				switch pk {
				case 1: // LONG：+0x160 不写
					ok = false
				case 2: // TOP
					if ck == 1 {
						ok = c.lane < 0
					} else if ck != 2 {
						ok = false
					}
				default: // 0 普通（滑动 kind3..5 也走 bVar18=false 分支）
					if ck == 1 {
						ok = c.lane >= 0
					} else if ck == 2 {
						ok = false
					}
				}
				if ok && c.hitT > p.hitT && math.Abs(p.head.x1-c.head.x1) <= 0.04 {
					links[prev] = ci
				}
			}
			prev = ci
		}
	}
	return links
}

// assignJrRebounds 复刻 .so JudgeEngine::prepareRebounds（0x19accc 起）：
// 对每个 isJustReflec 父音符（LiveNote+0x78==1）在**对方半场**的未来音符列表里选一个反弹子音符，
// 命中时由 launchJrChildren 把它的 endUs 保留为自身命中时间 → 子球飞行时长 = 子命中 − 父命中。
// 规则逐条对应 .so：
//  1. 候选列表 = 对方半场音符按命中时间升序（pool 顺序；upper_bound 从 time > 父命中时间 开始）；
//  2. 候选须满足 cand.time > 父 +0x130(tailTime) + 0x255a9(153001µs)；
//  3. 候选还未被别的父音符选为子球（LiveNote+0x18==-1）、谱面 parentId<0（+0x10）、非纵向/非 slide（+0x7c）；
//  4. Δ = cand.time − 父命中时间(+0xb8) 需在 [0.65·F, 1.65·F]（F=候选自己的飞行时长 µs），
//     扫描到 Δ > 1.65·maxF 就 break（maxF = 全谱最大飞行时长）；
//  5. 取 |Δ − F| 最小的候选（并列取先出现），占用它；没有候选则该父音符不生成攻击球。
//
// 另外 launchJrChildren 在选定子球后沿 +0x160（同链组、时间靠后的音符）顺次发射额外子球，
// 这里按谱面 chains 组同样补出后续链音符的球（起点仍是父命中时的球网中线，终点各自落点/命中时间）。
func (d *demoState) assignJrRebounds(chains [][]string, noteHit []int) {
	if d == nil || len(d.notes) == 0 {
		return
	}
	two := d.two
	n := len(d.notes)
	// 每个半场的候选索引表（按命中时间升序，稳定到原顺序），以及 1P 镜像时用的全表。
	var sideList [2][]int
	all := make([]int, 0, n)
	for i := range d.notes {
		s := 0
		if d.notes[i].side == chart.SideBlue {
			s = 1
		}
		sideList[s] = append(sideList[s], i)
		all = append(all, i)
	}
	byTime := func(list []int) {
		sort.SliceStable(list, func(a, b int) bool {
			ta, tb := d.notes[list[a]].hitT, d.notes[list[b]].hitT
			if ta != tb {
				return ta < tb
			}
			return list[a] < list[b]
		})
	}
	byTime(sideList[0])
	byTime(sideList[1])
	byTime(all)

	// maxF = 全谱音符飞行时长最大值（.so uVar26 取 computeFlightDurationUs(note.flightRatio) 的最大值）。
	maxFUs := int64(0)
	for i := range d.notes {
		if f := int64(math.Round(d.notes[i].head.baseFly * 1000)); f > maxFUs {
			maxFUs = f
		}
	}
	if maxFUs <= 0 {
		return
	}
	breakUs := demoJrBreakUs(maxFUs)

	// 父音符池顺序：谱面音符按时间升序处理（同刻保持稳定）。
	parents := make([]int, 0)
	for i := range d.notes {
		o := &d.notes[i]
		if o.jreflec && o.kind == demoObjNote && !o.top {
			parents = append(parents, i)
		}
	}
	sort.SliceStable(parents, func(a, b int) bool {
		ta, tb := d.notes[parents[a]].hitT, d.notes[parents[b]].hitT
		if ta != tb {
			return ta < tb
		}
		return parents[a] < parents[b]
	})

	// 顺链 next 表（+0x160）：按 .so 装载循环的 kind/lane/时间/x1≤0.04 条件逐组构建（v3.24）。
	chainNext := demoJrChainLinks(d, chains)
	claimed := make([]bool, n)
	for _, pi := range parents {
		p := &d.notes[pi]
		pUs := int64(math.Round(p.hitT * 1000))
		pTailUs := int64(math.Round(p.endT * 1000))
		if pTailUs < pUs {
			pTailUs = pUs
		}
		pSide := 0
		if p.side == chart.SideBlue {
			pSide = 1
		}
		var cands []int
		if two {
			cands = sideList[1-pSide]
		} else {
			// .so 1P（engine+0xdd9==0）把每个音符镜像复制到 side=1，因此对方半场表 = 全谱。
			cands = all
		}
		best := -1
		bestDist := int64(math.MaxInt64)
		for _, ci := range cands {
			c := &d.notes[ci]
			cUs := int64(math.Round(c.hitT * 1000))
			delta := cUs - pUs
			if delta > breakUs {
				break
			}
			if claimed[ci] || c.vert || (c.kind != demoObjNote && c.kind != demoObjLong) {
				continue
			}
			if cUs <= pTailUs+demoJrReboundMinGapUs {
				continue
			}
			fUs := int64(math.Round(c.head.baseFly * 1000))
			if fUs <= 0 {
				continue
			}
			if delta < demoJrLowerUs(fUs) || delta > demoJrUpperUs(fUs) {
				continue
			}
			dist := delta - fUs
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDist {
				bestDist = dist
				best = ci
			}
		}
		if best < 0 {
			continue
		}
		claimed[best] = true
		c := &d.notes[best]
		// .so launchJrChildren：
		//   1) 用**主球子音符自身原轨迹**在父命中时刻（a5b98 unclampedPositionAt(lVar6+0xd0, lVar6+0x90, launchTime)）
		//      取起点，夹 x∈[c,1−c]、y∈[0,0.5]（a5d7c FUN_001a5d7c）；
		//   2) 子球属对方半场，渲染 180° 翻转 → 攻方视角起点 (1−x, 1−y)；
		//   3) 折返 lane 由子音符 kind/lane 决定（普通 ±2；long/top ±1，lane 0/2 固定）。
		//   4) 同一次发射的顺链后继球共享主球起点（decomp local_90/dStack_88 固定）。
		lx, ly := c.head.posAt(p.hitT)
		lx = demoClamp(lx, demoCurve, 1-demoCurve)
		ly = demoClamp(ly, 0, 0.5)
		launchStartX := 1 - lx
		launchStartY := 1 - ly
		laneMag, laneFixed := demoJrChildLane(c)
		ball := func(ni int, durMS float64, laneMag, laneFixed int, primary bool) demoJrBallSpec {
			sw := &d.notes[ni]
			st := sw.vert || sw.kind == demoObjSlide
			return demoJrBallSpec{
				dur: durMS / 1000, targetX: 1 - sw.head.x1, targetY: 1 - sw.head.yEnd,
				startX: launchStartX, startY: launchStartY, laneMag: laneMag, laneFixed: laneFixed,
				gold: sw.jreflec, vert: sw.vert, straight: st, primary: primary,
			}
		}
		specs := []demoJrBallSpec{ball(best, c.hitT-p.hitT, laneMag, laneFixed, true)}
		// +0x160 顺链（a5c4c–a5d24）：从主球开始沿 next 指针逐个发射后续链音符为额外子球。
		// 复用主球 a5b98 算好的 local_90/dStack_88 起点；lane 按后继自身 kind/lane 重算；
		// endUs 保持各自谱面命中时间；+0x79 仍只有主球为 1（后继仅 +0x70=1，无 jrAttack 光弧）。
		for ni, ok := chainNext[best]; ok; ni, ok = chainNext[ni] {
			sw := &d.notes[ni]
			slm, slf := demoJrChildLane(sw)
			specs = append(specs, ball(ni, sw.hitT-p.hitT, slm, slf, false))
		}
		if pi < len(noteHit) && noteHit[pi] >= 0 && noteHit[pi] < len(d.hits) {
			ev := &d.hits[noteHit[pi]]
			ev.jrBalls = specs
			// 自动分支 w3=(主球子音符 x1>0.5)，换算为攻方视角方向（.so a5984/a5994 → a5bec）；
			// 2P 蓝侧 CPU 的 jrDir 随后由 applyCPUOpponent 用 nextBool 覆盖。
			if best >= 0 && best < len(d.notes) {
				ev.jrDir = demoJrAutoDir(d.notes[best].head.x1)
			}
		}
	}
}

// demoJrBallPuckElement 按 .so buildSceneSnapshot 普通球体分支（72583–72621）选择场景元素：
//   - 非纵向：子音符自己 +0x78==1 → goldPuck(10)，否则 normalPuck(8)；
//   - 纵向（+0x7c!=0）：对应 verticalGoldPuck(22) / verticalPuck(21)。
func demoJrBallPuckElement(b demoJrBallSpec) gameskin.Element {
	if b.vert {
		if b.gold {
			return gameskin.VerticalGoldPuck
		}
		return gameskin.VerticalPuck
	}
	if b.gold {
		return gameskin.GoldPuck
	}
	return gameskin.NormalPuck
}

// gmDrawJRPuck 画 JustReflec 金色圆盘（goldPuck(10)，按所属侧取红/蓝配色金盘）。
func (a *App) gmDrawJRPuck(c *canvas, blue bool, cx, cy, sz, opacity float32) bool {
	// 横滑金盘尺寸在 1.0→1.1 连续放大：固定按上限 1.1 烘焙一档，按当前 sz 缩放绘制。
	const maxScale = 1.10
	return a.gmDrawDemoPuckSized(c, blue, gameskin.GoldPuck, cx, cy, sz*maxScale, sz, opacity)
}

// gmDrawDemoPuck 画任意官方图集音符球体（normalPuck/goldPuck/vertical*），
// 与 gmDrawNoteHead 一致：蓝方（side==1）整体旋转 180°（.so 实例 angle = π）。
func (a *App) gmDrawDemoPuck(c *canvas, blue bool, el gameskin.Element, cx, cy, sz, opacity float32) bool {
	return a.gmDrawDemoPuckSized(c, blue, el, cx, cy, sz, sz, opacity)
}

// gmDrawDemoPuckSized 以固定 bakeSz 烘焙一档球体位图，按 dstSz 缩放绘制。
func (a *App) gmDrawDemoPuckSized(c *canvas, blue bool, el gameskin.Element, cx, cy, bakeSz, dstSz, opacity float32) bool {
	if c == nil || c.r == nil || bakeSz <= 0 || dstSz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, bakeSz)
	sp := sk.Puck(el, blue, px)
	if sp == nil {
		return false
	}
	rot := float32(0)
	if blue {
		rot = 180
	}
	key := fmt.Sprintf("jrpuck/%d/%d/%d", el, b2i(blue), px)
	return a.gmDrawSpriteRot(c, key, sp, cx, cy, dstSz, dstSz, opacity, rot)
}

// gmDrawJrAttack 画 jrAttack(11) 弧形光束（加法发光）。
func (a *App) gmDrawJrAttack(c *canvas, blue bool, cx, cy, diam, opacity, deg float32) bool {
	if c == nil || c.r == nil || diam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, diam)
	sp := sk.Effect(gameskin.JrAttack, blue, 0, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/jrattack/%d/%d", b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawJrSparkle 画 jrSparkle(20) 四角星芒（variant 0 大 / 1 中 / 2 小，加法发光）。
func (a *App) gmDrawJrSparkle(c *canvas, blue bool, variant uint32, cx, cy, diam, opacity, deg float32) bool {
	return a.gmDrawJrSparkleSized(c, blue, variant, cx, cy, diam, diam, opacity, deg)
}

// gmDrawJrSparkleSized 以 bakeDiam 烘焙（固定尺寸缓存）后按 dstDiam 绘制，供尺寸随动画连续变化的星爆复用位图。
func (a *App) gmDrawJrSparkleSized(c *canvas, blue bool, variant uint32, cx, cy, bakeDiam, dstDiam, opacity, deg float32) bool {
	if c == nil || c.r == nil || bakeDiam <= 0 || dstDiam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	if variant > 2 {
		variant = 2
	}
	px := gmBakePx(c, bakeDiam)
	sp := sk.Effect(gameskin.JrSparkle, blue, variant, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/jrsparkle/%d/%d/%d", b2i(blue), variant, px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, dstDiam, dstDiam, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// drawDemoJRFx 画 JustReflec 命中后的横滑金盘 + .so 真实子球（prepareRebounds 选出，
// 飞行时长 = 子音符命中时间 − 父命中时间）匀速折返 → 对方判定线星爆。
//
// v3.21 按 .so buildSceneSnapshot 修正：
//   - 未发射的金色加分音符不再画任何独立方向/光弧素材（jrAttack/jrSparkle 只在 +0x79 主球上）；
//   - 只有主球（primary=true，对应 +0x79=1）画 jrAttack 光弧 + 沿轨迹 60Hz jrSparkle 拖尾；
//   - 每颗球的球体按其被选中的子音符自身 +0x78/+0x7c 选择 normalPuck/goldPuck/vertical*，
//     顺链子球（+0x70=1 但 +0x79=0）只有普通球体，不带光弧/星芒。
func (a *App) drawDemoJRFx(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || d.phase != demoPlaying || c.r == nil {
		return
	}
	sk := a.gmSkin()
	if sk == nil {
		return
	}
	t := d.animT
	for i := range d.jrfx {
		f := &d.jrfx[i]
		age := t - f.t0
		if age < 0 || age >= f.life() {
			continue
		}
		v := L.view(f.side)
		blue := f.side == chart.SideBlue
		sz := L.noteSize(f.side, 36)
		r, g, b := demoRGB(f.side, true)

		// 阶段 1：金色音符沿判定线横滑（用户要求的自动演奏横滑表现；父音符不画 jrAttack 方向素材）。
		if age <= demoJrSlideDur {
			u := float32(demoClamp(age/demoJrSlideDur, 0, 1))
			xNow := demoJrSlideX(*f, age)
			sx0, sy := v.pt(f.x, 1.0)
			sx, _ := v.pt(xNow, 1.0)
			ease := 1 - (1-u)*(1-u)
			fade := 1 - float32(math.Pow(float64(u), 6))

			// 横滑光带（加法发光）
			c.r.SetAdditive(true)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(r, g, b, 0.30*fade), sz*0.72, render.CapRound, render.DashSolid)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(1.0, 0.86, 0.45, 0.75*fade), sz*0.28, render.CapRound, render.DashSolid)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(1.0, 0.98, 0.86, 0.9*fade), sz*0.09, render.CapRound, render.DashSolid)
			c.r.SetAdditive(false)

			// 横滑金盘（只有球体本身，没有独立的 jrAttack 光弧/星芒）
			puckSz := sz * (1 + 0.10*ease)
			a.gmDrawJRPuck(c, blue, sx, sy, puckSz, fade)
		}

		// 阶段 2/3：每颗 .so 子球各自按 [0,dur] 飞行，到达后各自在落点播放星爆。
		for bi, ball := range f.balls {
			if age < ball.dur {
				bx, by, ok, _ := demoJrBallPos(*f, ball, age)
				if ok {
					sx, sy := v.pt(bx, by)
					ballSz := sz

					if ball.primary {
						// jrAttack(11) 朝向 = .so buildSceneSnapshot a7724–a77b4：
						// 主球折返轨迹在 now 与 now+1µs 的位置差，乘视口 scaleX/scaleY 后 atan2。
						// 这里在 float64 的攻方 court 坐标里取 1µs 差分，再乘 v.dx/v.dy 的像素尺度，
						// 避免 float32 屏幕坐标相减的量化误差；v 的翻转/镜像已包含在 v.dx/v.dy 符号里，
						// 与官方单视口 (side==1 取 1−x,1−y) 的屏幕切线完全同向。
						const dtSec = 1e-6
						bx2, by2, ok2, _ := demoJrBallPos(*f, ball, age+dtSec)
						if !ok2 {
							bx2, by2 = ball.targetX, ball.targetY
						}
						deg := demoJrArcDeg(float32(v.dx*(bx2-bx)), float32(v.dy*(by2-by)))
						a.gmDrawJrAttack(c, blue, sx, sy, ballSz*demoJrAttackScale, 0.90, deg)
						// jrSparkle(20)：窗口 [max(start, now−444ms), min(now, hit)] 内
						// 每 16.667ms 一颗，位置取主球过去时刻的折返轨迹点再抖 ±球半径。
						a.drawDemoJrBallSparkles(c, v, *f, ball, age, blue, ballSz, bi)
					}

					// 球体：按子音符自己的 +0x78/+0x7c 选元素（普通子音符 = normalPuck，
					// 不是统一的 GoldPuck；蓝方实例旋转 180°）。
					a.gmDrawDemoPuck(c, blue, demoJrBallPuckElement(ball), sx, sy, ballSz, 1)
				}
				continue
			}
			// 阶段 3：命中对方判定线的星爆（不残留）。
			u := float32(demoClamp((age-ball.dur)/demoJrImpactDur, 0, 1))
			if u >= 1 {
				continue
			}
			sx, sy := v.pt(ball.targetX, ball.targetY)
			fade := (1 - u) * (1 - u)
			base := float32(0.058) * v.runX()

			c.r.SetAdditive(true)
			rad := base * (1.2 + 1.4*u)
			c.r.FillEllipseRadialGradient(sx, sy, rad, rad, sx, sy, rad,
				render.Stop{Pos: 0, Color: rgba(1.0, 0.94, 0.70, 0.55*fade)},
				render.Stop{Pos: 0.5, Color: rgba(r, g, b, 0.28*fade)},
				render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
			rr := base * (0.6 + 1.9*u)
			c.r.StrokeEllipse(sx, sy, rr, rr, rgba(255, 240, 200, 0.85*fade), 2.4*(1-u)+0.6, render.DashSolid)
			c.r.StrokeEllipse(sx, sy, rr*1.2, rr*1.2, rgba(r, g, b, 0.55*fade), 3.4*(1-u)+0.6, render.DashSolid)
			if sp := sk.Effect(gameskin.ChordSunburst, blue, 0, gmBakePx(c, base*3.2)); sp != nil {
				diam := base * (2.4 + 2.6*u)
				// 精灵按固定尺寸（base*3.2）烘焙一次复用，随动画放大只改绘制矩形，避免每帧新建位图/上传纹理。
				key := fmt.Sprintf("fx/%d/%d/0/%d", gameskin.ChordSunburst, b2i(blue), gmBakePx(c, base*3.2))
				a.gmDraw(c, key, sp, rect(sx-diam/2, sy-diam/2, diam, diam), fade*0.85)
			}
			c.r.SetAdditive(false)
			star := base * (2.2 + 3.4*u)
			// 星爆从 base*2.2 扩大到 base*5.6：固定按最大尺寸烘焙一次，绘制时缩放，避免每帧按新尺寸重烘焙。
			a.gmDrawJrSparkleSized(c, blue, 0, sx, sy, base*5.6, star, fade, float32(u*90))
		}
	}
}

// drawDemoJrBallSparkles 复刻 .so buildSceneSnapshot 71972–72097 的 jrSparkle(20)：
// 只在 +0x79==1 的主球上发射；每 0x411b=16667µs 一步，显示最近 444444µs 内仍存活的粒子；
// 粒子位置 = 主球折返轨迹在该过去时刻的位置 + 球半径内随机抖 (±radius)，
// 尺寸 = radius × (0.42+0.14·rand，≤0.56)，alpha = 0.8 × (1 − age/444444)，变体 hash%3。
func (a *App) drawDemoJrBallSparkles(c *canvas, v demoCourtView, f demoJrFx, ball demoJrBallSpec, age float64, blue bool, puckSz float32, bi int) {
	if age < 0 || ball.dur <= 0 {
		return
	}
	life := demoJrSparkleLifeMS / 1000.0
	winStart := math.Max(0, age-life)
	winEnd := math.Min(age, ball.dur)
	if winEnd <= winStart {
		return
	}
	stepSec := demoJrSparkleStepMS / 1000.0
	step0 := int64(math.Ceil(winStart/stepSec - 1e-9))
	step1 := int64(math.Floor(winEnd/stepSec + 1e-9))
	radiusPx := puckSz * 0.5
	seed := f.seed + 100 + uint32(bi)*31
	for step := step0; step <= step1; step++ {
		st := float64(step) * stepSec
		spAge := age - st
		if spAge < 0 || spAge > life {
			continue
		}
		x, y, ok, _ := demoJrBallPos(f, ball, st)
		if !ok {
			continue
		}
		sx, sy := v.pt(x, y)
		h := demoJrHash(seed, step)
		rx := float32((float64(h&0xffff)/65535.0)*2 - 1)
		ry := float32((float64((h>>16)&0xffff)/65535.0)*2 - 1)
		px := sx + radiusPx*rx
		py := sy + radiusPx*ry
		fsc := demoJrSparkleBase + (float64((h>>32)&0xffff)/65535.0)*demoJrSparkleSpan
		if fsc > demoJrSparkleMax {
			fsc = demoJrSparkleMax
		}
		variant := uint32(h % 3)
		alpha := float32(demoJrSparkleAlpha * (1 - spAge/life))
		// fsc 在 0.42..0.56 随机：统一按上限 0.56 烘焙一档，按实际 fsc 缩放绘制。
		a.gmDrawJrSparkleSized(c, blue, variant, px, py, puckSz*demoJrSparkleMax, puckSz*float32(fsc), alpha, 0)
	}
}

// demoJrFlickDir 决定一次 JustReflec 命中的横滑方向：向靠近的一侧边缘甩出；正中轨左右交替。
func demoJrFlickDir(x float64, jrCount int) int {
	if x < 0.5 {
		return -1
	}
	if x > 0.5 {
		return 1
	}
	if jrCount&1 == 0 {
		return -1
	}
	return 1
}
