package rb

// CPU 对手 AI（还原自 v1.2.0 libandroid_platform.so 的 rbcore::CpuRivalAgent）：
//   - skill 取值 1..10（越界钳到 1..10），构造时从对应 skillRanges 区间里随机抽一个
//     本局能力值 s ∈ [0, 1]；
//   - 两条互不干扰的 SplitMix64 随机流：
//       stateA（seed + γ）用于逐音符判定 nextJudgment；
//       stateB（seed ^ γ）用于 JustReflec 触发 rollJustReflec 与方向 nextBool。
//   - 每条 CPU 音符的判定在谱面装载时一次性生成：P(JUST)=s²、P(GREAT)=s−s²、
//     P(GOOD)=s(1−s)（即 2s−s² 阈值）、P(MISS)=(1−s)²。
//   - CPU 不会读谱面几何或自己的拨片位置来瞄准/判定；没有反应延迟、没有早晚偏移，
//     命中音符时时间误差固定为 0，MISS 固定排在音符基准时间 +153001µs（刚好越过
//     ±102ms 漏键窗口）由判定时间线按 MISS 结算。
//   - JustReflec 只在 CPU 拿到 JUST 的音符头部触发：JR 槽位 ≥10000 且开关开启时，
//     用 rollJustReflec 掷 jrProbability[skill]，成功后 nextBool 决定子球滑动方向。
//   - trackPaddleX 只是 smoothstep 位置插值辅助函数（导出但 .so 内部无调用点）。

const (
	cpuGolden  = uint64(0x9e3779b97f4a7c15)
	cpuMul1    = uint64(0xbf58476d1ce4e5b9)
	cpuMul2    = uint64(0x94d049bb133111eb)
	cpuJRFull  = 50000
	cpuJRCost  = 10000
	cpuMissLag = int64(153001) // 0x255a9 µs：MISS 合成事件相对音符基准时间的延迟
)

// CPUJudgment 是 CPU 对手 AI 生成的四种判定结果（0..3）。
type CPUJudgment int

const (
	CPUJust  CPUJudgment = 0 // 最高判定
	CPUGreat CPUJudgment = 1
	CPUGood  CPUJudgment = 2
	CPUMiss  CPUJudgment = 3
)

// cpuSkillRanges 对应 .so 的 CpuRivalAgent::skillRanges（10 档，闭区间）。
var cpuSkillRanges = [10][2]float64{
	{0.45, 0.525},
	{0.525, 0.575},
	{0.575, 0.63},
	{0.63, 0.7},
	{0.7, 0.73},
	{0.73, 0.77},
	{0.77, 0.8},
	{0.8, 0.83},
	{0.83, 0.85},
	{0.85, 0.91},
}

// cpuJRProb 对应 skillRanges 紧后面的 10 个 double（等级 1..10）。
var cpuJRProb = [10]float64{
	0.02, 0.02, 0.02, 0.02, 0.05,
	0.1, 0.1, 0.6, 0.6, 0.7,
}

// CPURivalAgent 是 rbcore::CpuRivalAgent 的等价 Go 实现。
type CPURivalAgent struct {
	level  int
	stateA uint64
	stateB uint64
	s      float64
}

// NewCPURivalAgent 对应 CpuRivalAgent::CpuRivalAgent(int skill, uint64 seed)。
func NewCPURivalAgent(level int, seed uint64) *CPURivalAgent {
	if level < 1 {
		level = 1
	} else if level > 10 {
		level = 10
	}
	a := &CPURivalAgent{
		level:  level,
		stateA: seed + cpuGolden,
		stateB: seed ^ cpuGolden,
	}
	lo, hi := cpuSkillRanges[level-1][0], cpuSkillRanges[level-1][1]
	s := lo + cpuUnit(a.stateA)*(hi-lo)
	if s > 1 {
		s = 1
	} else if s < 0 {
		s = 0
	}
	a.s = s
	return a
}

// Level 返回钳制后的技能等级（1..10）。
func (a *CPURivalAgent) Level() int { return a.level }

// Skill 返回本局抽到的能力值 s。
func (a *CPURivalAgent) Skill() float64 { return a.s }

// JRProbability 对应 CpuRivalAgent::jrProbability()。
func (a *CPURivalAgent) JRProbability() float64 { return cpuJRProb[a.level-1] }

// NextJudgment 对应 CpuRivalAgent::nextJudgment()：先推进一步 stateA 再抽样。
func (a *CPURivalAgent) NextJudgment() CPUJudgment {
	a.stateA += cpuGolden
	r := cpuUnit(a.stateA)
	s := a.s
	if r < s*s {
		return CPUJust
	}
	if r < s {
		return CPUGreat
	}
	if r < 2*s-s*s {
		return CPUGood
	}
	return CPUMiss
}

// RollJustReflec 对应 CpuRivalAgent::rollJustReflec()：推进 stateB 并掷 JR 概率。
func (a *CPURivalAgent) RollJustReflec() bool {
	a.stateB += cpuGolden
	return cpuUnit(a.stateB) < cpuJRProb[a.level-1]
}

// NextBool 对应 CpuRivalAgent::nextBool()：再推进一次 stateB，取混合值最高位。
func (a *CPURivalAgent) NextBool() bool {
	a.stateB += cpuGolden
	return cpuMix64(a.stateB)>>63 != 0
}

// TrackPaddleX 对应 CpuRivalAgent::trackPaddleX(from, target, t)：
// 先把 t 钳到 [0,1]，s = t²(3−2t)，再在 from→target 间插值；同号时结果夹在两端之间。
func TrackPaddleX(from, target, t float64) float64 {
	if t > 1 {
		t = 1
	} else if t < 0 {
		t = 0
	}
	s := t * t * (3 - 2*t)
	if (from > 0 && target > 0) || (from < 0 && target < 0) {
		if s == 1 {
			return target
		}
		d := from + (target-from)*s
		hi, lo := from, target
		if lo > hi {
			lo, hi = hi, lo
		}
		if d < lo {
			return lo
		}
		if d > hi {
			return hi
		}
		return d
	}
	return from*(1-s) + target*s
}

// cpuMix64 是 SplitMix64 的 z 混合（不含 state += γ）。
func cpuMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * cpuMul1
	z = (z ^ (z >> 27)) * cpuMul2
	return z
}

// cpuUnit 把一次 SplitMix64 输出映射到 [0,1)：等价于 .so 的
// ((z>>42) ^ (z>>11)) / 2^53。
func cpuUnit(z uint64) float64 {
	z = cpuMix64(z)
	return float64((z>>42)^(z>>11)) / float64(uint64(1)<<53)
}
