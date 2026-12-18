// 诊断：把 .rb 转成编辑器音符模型后打印统计与样本。
// 用法：go run ./parity/v7notes <rb> [diff]
package main

import (
	"fmt"
	"os"
	"sort"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: v7notes <rb> [Basic|Medium|Hard]")
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("读取失败:", err)
		return
	}
	pkg, err := rb.LoadRbPackage(data)
	if err != nil {
		fmt.Println("解包失败:", err)
		return
	}
	diff := "Basic"
	if len(os.Args) > 2 {
		diff = os.Args[2]
	}
	c := pkg.Charts[chart.Difficulty(diff)]
	if c == nil {
		fmt.Println("没有该难度")
		return
	}
	fmt.Printf("version=%d bpm=%v endTime=%d notes=%d bpms=%d slides=%d\n", c.Version, c.Bpm, c.EndTime, len(c.Notes), len(c.Bpms), len(c.Slides))
	notes := rb.ChartToNotes(c, 0)
	laneCount := map[int]int{}
	sideCount := map[string]int{}
	kindCount := map[string]int{}
	randomCount := 0
	minT, maxT := 1e18, -1e18
	for i := range notes {
		n := &notes[i]
		laneCount[int(n.Lane)]++
		sideCount[string(n.Side)]++
		kindCount[string(n.Kind)]++
		if n.IsRandom() {
			randomCount++
		}
		if n.Time < minT {
			minT = n.Time
		}
		if n.Time > maxT {
			maxT = n.Time
		}
	}
	fmt.Printf("MNote=%d random=%d time=[%.0f, %.0f]\n", len(notes), randomCount, minT, maxT)
	fmt.Printf("side=%v kind=%v\n", sideCount, kindCount)
	var lanes []int
	for k := range laneCount {
		lanes = append(lanes, k)
	}
	sort.Ints(lanes)
	fmt.Print("lane=")
	for _, k := range lanes {
		fmt.Printf("%d:%d ", k, laneCount[k])
	}
	fmt.Println()
	sort.Slice(notes, func(a, b int) bool { return notes[a].Time < notes[b].Time })
	for i := 0; i < len(notes) && i < 24; i++ {
		n := notes[i]
		fmt.Printf("  #%d t=%.0f lane=%v side=%s kind=%s fly=%v long=%v top=%v random=%v\n",
			i, n.Time, n.Lane, n.Side, n.Kind, fmtNum(n.Fly), fmtNum(n.LongTime), n.Top, n.IsRandom())
	}
}

func fmtNum(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f", *p)
}