// 单包谱面细节探针：打印 BPM / endTime / 音符时间范围与前若干个音符，用于定位“画布空白”的谱面。
// 用法：go run ./parity/chartprobe <rb> [Basic|Medium|Hard]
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
		fmt.Println("用法：chartprobe <rb> [Basic|Medium|Hard]")
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println("读文件失败:", err)
		return
	}
	p, err := rb.LoadRbPackage(data)
	if err != nil {
		fmt.Println("加载失败:", err)
		return
	}
	want := "Hard"
	if len(os.Args) > 2 {
		want = os.Args[2]
	}
	d := chart.Hard
	switch want {
	case "Basic":
		d = chart.Basic
	case "Medium":
		d = chart.Medium
	}
	c := p.Charts[d]
	if c == nil {
		fmt.Printf("%s: 该难度未解析出来\n", want)
		return
	}
	fmt.Printf("曲名=%q 版本=%d 头部BPM=%.3f endTime=%d 音符=%d BPM事件=%d slide=%d\n",
		rb.Str(p.Info.Title), c.Version, c.Bpm, c.EndTime, len(c.Notes), len(c.Bpms), len(c.Slides))
	if len(c.Bpms) > 0 {
		for i, b := range c.Bpms {
			if i >= 8 {
				fmt.Println("  …")
				break
			}
			fmt.Printf("  BPM#%d t=%d bpm=%.3f\n", i, b.Time, b.Bpm)
		}
	}
	if len(c.Notes) == 0 {
		return
	}
	times := make([]int, 0, len(c.Notes))
	for _, n := range c.Notes {
		times = append(times, n.HitTime)
	}
	sort.Ints(times)
	fmt.Printf("命中时间 min=%d max=%d 中位=%d\n", times[0], times[len(times)-1], times[len(times)/2])
	for i, n := range c.Notes {
		if i >= 8 {
			break
		}
		fmt.Printf("  note#%d start=%d fly=%d hit=%d pos=%d color=%d type=%d long=%d flags=%#x\n",
			i, n.StartTime, n.FlyTime, n.HitTime, n.Position, n.Color, n.Type, n.LongTime, n.Flags)
	}
}