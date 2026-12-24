package ui

import (
	"sort"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// v3.23：官方 CPU 对手算法接入演示模式（P2 蓝侧）。
//
// .so 依据（libandroid_platform_v120.so / so_decompiled_v120.c）：
//   - JudgeEngine ctor 0x97f2c–0x97f38：CpuRivalAgent(skill=JudgeSettings+0x1c, seed=+0x20)，
//     放在 engine+0xd0；CPU 侧判定在装载时通过 CpuRivalAgent::nextJudgment() 预生成
//     （advanceCpuTo 0x199880 / 0x199ac4，owner==1 的音符每条调一次；非 MISS 的长按尾复用同判定）。
//   - 分布：JUST=s²、GREAT=s−s²、GOOD=s(1−s)、MISS=(1−s)²；MISS 合成事件固定晚 153001µs。
//   - CPU JustReflec：spawnChildren 0x1a4048–0x1a40d4：仅 owner==1 且本音符判定 JUST、
//     CPU 开关开启、CPU JR 槽 +0x1dc ≥10000 时先 rollJustReflec()（失败只耗随机数、不发射也不扣能），
//     成功后 nextBool() 作为 launchJrChildren 第三参数决定折返 lane 符号，发射成功才扣 10000。
//   - JR 充能：recordJudgment 只在音符头（part != tail）调用 chargeJr；表 DAT_0012f920：
//     Basic [500,300,100] / Medium [400,200,100] / Hard [300,200,100]（JUST,GREAT,GOOD），MISS 不充能。
//
// 与 .so 的刻意差异：用户此前明确要求「能量槽大于 1 才能用、一条对应一次」「0 能量不应触发加分」，
// 因此 P2 CPU 的 JR 发射门槛同样采用 demoJRMinStock=2 条（20000），而不是 .so 原版 ≥10000。

// demoCPUMissLagUs 对应 .so CpuRivalAgent MISS 合成事件相对音符基准时间的固定延迟 0x255a9 µs。
const demoCPUMissLagUs = 153001

// demoJRChargePerJudge 返回 chargeJr 对指定判定的充能值（MISS=0）。
func demoJRChargePerJudge(diff string, j demoJudge) int {
	if j > demoJudgeGood {
		return 0
	}
	switch diff {
	case "Basic":
		return [...]int{500, 300, 100}[j]
	case "Medium":
		return [...]int{400, 200, 100}[j]
	default: // Hard / 未知难度
		return [...]int{300, 200, 100}[j]
	}
}

// demoJrAutoDir 复刻 .so 自动分支 a5984–a5994（P1 自动演奏）传给 launchJrChildren 的方向位：
//   d1 = [x21+0x98] = 子音符 Trajectory.x1（不是 yEnd！+0x90=x0、+0x98=x1、+0xa0=yEnd、+0xc8=yStart）；
//   w3 = (x1 > 0.5)。
// launchJrChildren（a5be4–a5c08）在子音符本地坐标里：w3=true → lane=+mag，false → lane=−mag；
// 子球在对方半场渲染时 180° 翻转，攻方视角折返方向取反 → w3=true 对应 dir=-1，false 对应 +1。
// 因此必须等 prepareRebounds 选出主球子音符之后，用该主球的 x1 计算；不能用父音符 yEnd。
func demoJrAutoDir(x1 float64) int {
	if x1 > 0.5 {
		return -1
	}
	return 1
}

// demoJrCPUDir 把官方 CpuRivalAgent::nextBool() 结果换算成攻方视角折返方向（±1）：
// nextBool=true → 子球 local lane +2；对方半场翻转后攻方视角为 −2 ⇒ dir=-1。
func demoJrCPUDir(bit bool) int {
	if bit {
		return -1
	}
	return 1
}

// applyCPUOpponent 把 2P 蓝侧（P2）接入官方 CpuRivalAgent：
//  1. 按 demoState.notes 顺序为蓝侧每个音符对象调用一次 NextJudgment()（独立 stateA 流）；
//  2. 把判定写入该音符的所有事件；MISS 事件时间改为 hit+153001µs 并删除长按尾/后续 slide 节点；
//  3. 按时间顺序模拟 P2 JR 槽：非 MISS 音符头按难度/判定充能；JUST 的金色 JustReflec
//     在槽位 ≥ demoJRMinStock 条时调用 RollJustReflec()，成功后再 NextBool() 取方向，
//     有反弹子球（launchJrChildren 成功）才扣 10000 并标记 jrLaunch/jrDir；roll 失败不发射不扣能。
func (d *demoState) applyCPUOpponent(seed uint64) {
	if d == nil || !d.two || len(d.hits) == 0 {
		return
	}
	agent := rb.NewCPURivalAgent(demoCPUSkillLevel, seed)
	judges := make(map[int]demoJudge, len(d.notes)/2)
	for i := range d.notes {
		if d.notes[i].side != chart.SideBlue {
			continue
		}
		judges[i] = demoJudge(agent.NextJudgment())
	}
	// 附着判定；CPU MISS 只保留音符头事件（长按尾/slide 后续节点由 MISS 头吞掉，不产生命中特效）。
	out := d.hits[:0]
	for i := range d.hits {
		ev := d.hits[i]
		if ev.noteIdx >= 0 && ev.noteIdx < len(d.notes) && d.notes[ev.noteIdx].side == chart.SideBlue {
			ev.cpu = true
			if j, ok := judges[ev.noteIdx]; ok {
				ev.judge = j
				if j == demoJudgeMiss {
					if ev.small {
						continue
					}
					ev.t += float64(demoCPUMissLagUs) / 1000.0
					ev.jrBalls = nil
				}
			}
			// 蓝侧 JustReflec 的 jrDir 只能由 CPU NextBool 决定；清掉构建期为红侧预写的自动方向。
			if ev.jreflec {
				ev.jrDir = 0
			}
		}
		out = append(out, ev)
	}
	d.hits = out
	sort.SliceStable(d.hits, func(i, j int) bool { return d.hits[i].t < d.hits[j].t })

	// 时间线模拟 CPU JR 槽与 roll/nextBool 消耗顺序（stateB 只在真正需要 roll 时推进）。
	jr := 0
	for i := range d.hits {
		ev := &d.hits[i]
		if !ev.cpu || ev.judge == demoJudgeMiss {
			continue
		}
		if !ev.noCharge {
			jr += demoJRChargePerJudge(d.diff, ev.judge)
			if jr > demoJRPointMax {
				jr = demoJRPointMax
			}
		}
		if !ev.jreflec || ev.judge != demoJudgeJust || ev.small {
			continue
		}
		if jr < demoJRMinStock*demoJRPointPerStock || len(ev.jrBalls) == 0 {
			// recordJudgment a3968–a3970：子球向量为空时压根不调用 spawnChildren，
			// 不消耗 roll/nextBool，也不扣能。
			continue
		}
		if !agent.RollJustReflec() {
			continue
		}
		bit := agent.NextBool()
		ev.jrLaunch = true
		ev.jrDir = demoJrCPUDir(bit)
		jr -= demoJRPointPerStock
	}
}