package chart

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// jsRound 复刻 JS Math.round：对 .5 向 +∞ 取整（Go 的 math.Round 是远离零）。
func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	if x < 0 && x >= -0.5 {
		return math.Copysign(0, -1)
	}
	return math.Floor(x + 0.5)
}

// clamp 与上游 util.ts 一致。
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// clampInt 对应 clamp(Math.round(lane), 0, hi)。
func clampInt(v, lo, hi float64) float64 {
	return clamp(jsRound(v), lo, hi)
}

// Fmt 复刻 util.ts 的 fmt：毫秒 → mm:ss.mmm。
func Fmt(ms float64) string {
	safe := 0.0
	if !math.IsNaN(ms) && !math.IsInf(ms, 0) {
		safe = math.Max(0, ms)
	}
	m := math.Floor(safe / 60000)
	s := math.Floor(math.Mod(safe, 60000) / 1000)
	f := math.Floor(math.Mod(safe, 1000))
	return fmt.Sprintf("%02d:%02d.%03d", int(m), int(s), int(f))
}

// round3 对应 placement.ts 的 round3。
func round3(v float64) float64 {
	return jsRound(v*1000) / 1000
}

// formatJSNumber 复刻 JS 的 String(number)（常见范围）。
func formatJSNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	if math.IsNaN(v) {
		return "NaN"
	}
	if math.IsInf(v, 1) {
		return "Infinity"
	}
	if math.IsInf(v, -1) {
		return "-Infinity"
	}
	av := math.Abs(v)
	if av >= 1e21 || av < 1e-6 {
		s := strconv.FormatFloat(v, 'e', -1, 64)
		// Go: 1e+21 / 1e-07；JS: 1e+21 / 1e-7（指数前导零去掉）
		if i := strings.IndexAny(s, "eE"); i >= 0 {
			mant, exp := s[:i], s[i+1:]
			sign := ""
			if len(exp) > 0 && (exp[0] == '+' || exp[0] == '-') {
				sign, exp = string(exp[0]), exp[1:]
			}
			exp = strings.TrimLeft(exp, "0")
			if exp == "" {
				exp = "0"
			}
			s = mant + "e" + sign + exp
		}
		return s
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}