package rb

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
)

// Issue 是校验问题。
type Issue struct {
	Level string // "error" | "warn"
	Text  string
}

const maxChartNotes = 0xffff

func fmtJS(v float64) string {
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
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func sameTop(a, b *chart.MNote) bool {
	if a.Top == nil || b.Top == nil {
		return a.Top == nil && b.Top == nil
	}
	return *a.Top == *b.Top
}

// ValidateChart 是导出 / 保存前的基本校验。
func ValidateChart(c *chart.ChartData) []Issue {
	out := []Issue{}
	ids := map[string]bool{}
	byID := map[string]*chart.MNote{}

	if len(c.Notes) > maxChartNotes {
		out = append(out, Issue{"error", fmt.Sprintf("音符数量 %d 超过 %d，导出会溢出", len(c.Notes), maxChartNotes)})
	}

	for i := range c.Notes {
		n := &c.Notes[i]
		if ids[n.ID] {
			out = append(out, Issue{"error", "音符 id 重复：" + n.ID})
		}
		ids[n.ID] = true
		byID[n.ID] = n
		if math.IsNaN(n.Time) || math.IsInf(n.Time, 0) || n.Time < 0 {
			out = append(out, Issue{"error", "音符 " + n.ID + " 时间非法（" + fmtJS(n.Time) + "）"})
		}
		if n.Kind == chart.KindLong {
			lt := n.GetLongTime()
			if !(lt > 0) {
				out = append(out, Issue{"warn", "长按 " + n.ID + " 长度为 0"})
			} else if lt > 30000 {
				out = append(out, Issue{"warn", "长按 " + n.ID + " 超过 30 秒"})
			}
		}
		if n.Kind == chart.KindSlide {
			path := n.SlidePath
			if len(path) < 2 {
				out = append(out, Issue{"warn", "slide " + n.ID + " 没有终点"})
			}
			for i := 1; i < len(path); i++ {
				if path[i].Time <= path[i-1].Time {
					out = append(out, Issue{"error", "slide " + n.ID + " 第 " + strconv.Itoa(i+1) + " 个节点时间没有递增"})
					break
				}
			}
			for _, p := range path {
				if p.Lane < 0 || p.Lane > 6 {
					out = append(out, Issue{"error", "slide " + n.ID + " 节点轨道越界（" + fmtJS(p.Lane) + "）"})
					break
				}
			}
		} else if !n.IsRandom() {
			hi := 6.0
			if n.IsTop() {
				hi = 2.0
			}
			if n.Lane < 0 || n.Lane > hi {
				out = append(out, Issue{"warn", "音符 " + n.ID + " 轨道越界（" + fmtJS(n.Lane) + "）"})
			}
		}
		if n.IsRandom() && n.IsTop() {
			out = append(out, Issue{"warn", "上排音符 " + n.ID + " 不能是随机轨道（客户端只随机主轨）"})
		}
		if n.IsVo() && n.IsTop() {
			out = append(out, Issue{"warn", "上排音符 " + n.ID + " 不该带 VO（直着下落）"})
		}
	}

	// 长按和同侧同轨的其它音符重叠：客户端会漏判
	for i := range c.Notes {
		n := &c.Notes[i]
		if n.Kind != chart.KindLong || !(n.GetLongTime() > 0) {
			continue
		}
		end := n.Time + n.GetLongTime()
		for j := range c.Notes {
			m := &c.Notes[j]
			if i == j || m.Side != n.Side || !sameTop(m, n) || m.Lane != n.Lane {
				continue
			}
			if m.Time > n.Time+1 && m.Time < end-1 {
				out = append(out, Issue{"warn", "长按 " + n.ID + " 与同轨音符 " + m.ID + " 重叠（" + strconv.FormatFloat(jsRound(m.Time), 'f', 0, 64) + "ms）"})
				break
			}
		}
	}

	for _, ev := range c.BpmEvents {
		if math.IsNaN(ev.Time) || math.IsInf(ev.Time, 0) || ev.Time < 0 {
			out = append(out, Issue{"error", "BPM 事件时间非法（" + fmtJS(ev.Time) + "）"})
		}
		if !(ev.Bpm > 0) || math.IsNaN(ev.Bpm) || math.IsInf(ev.Bpm, 0) {
			out = append(out, Issue{"error", "BPM 数值非法（" + fmtJS(ev.Bpm) + "）"})
		}
	}
	if len(c.BpmEvents) == 0 {
		out = append(out, Issue{"error", "至少需要一条 BPM 线（没有任何 BPM 事件）"})
	}

	for _, l := range c.Links {
		if !ids[l.From] || !ids[l.To] {
			out = append(out, Issue{"error", "反射连线指向不存在的音符（" + l.From + " → " + l.To + "）"})
			continue
		}
		if l.From == l.To {
			out = append(out, Issue{"warn", "反射连线自连（" + l.From + "）"})
		}
		a := byID[l.From]
		b := byID[l.To]
		if a != nil && b != nil && a.Side == b.Side {
			out = append(out, Issue{"warn", "反射必须跨侧（" + l.From + " 与 " + l.To + " 同侧）"})
		}
	}

	for _, g := range c.Chains {
		if len(g) < 2 {
			out = append(out, Issue{"warn", "chain 少于两颗音符"})
		}
		laneSet := map[float64]bool{}
		for _, id := range g {
			n := byID[id]
			if n == nil {
				out = append(out, Issue{"error", "chain 引用了不存在的音符（" + id + "）"})
				continue
			}
			if !n.IsRandom() {
				laneSet[n.Lane] = true
			}
		}
		if len(laneSet) > 1 {
			lanes := make([]float64, 0, len(laneSet))
			for l := range laneSet {
				lanes = append(lanes, l)
			}
			sort.Float64s(lanes)
			parts := make([]string, len(lanes))
			for i, l := range lanes {
				parts[i] = fmtJS(l + 1)
			}
			out = append(out, Issue{"error", "chain 里的非随机音符必须在同一条轨道（" + strings.Join(parts, "、") + " 轨）"})
		}
	}
	for _, id := range chart.DuplicateChainNotes(c.Chains) {
		out = append(out, Issue{"error", "音符 " + id + " 同时在多条 chain 里"})
	}
	return out
}

// HasError 判断问题列表里有没有 error。
func HasError(issues []Issue) bool {
	for _, i := range issues {
		if i.Level == "error" {
			return true
		}
	}
	return false
}