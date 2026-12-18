// 交叉校验：把包内 bgm 导出后用 Go 解码，打印 RMS(dB)/时长/峰值，供与 ffmpeg astats 对照。
// 用法：go run ./parity/audiocheck <rb 路径> [导出的 m4a 路径]
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"rbeditor/internal/audio"
	"rbeditor/internal/rb"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: audiocheck <rb> [out.m4a]")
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
	if len(os.Args) > 2 {
		if err := os.WriteFile(os.Args[2], pkg.Bgm, 0644); err != nil {
			fmt.Println("写出 m4a 失败:", err)
		} else {
			fmt.Println("已导出 m4a:", os.Args[2], len(pkg.Bgm), "字节")
		}
	}
	dec, err := audio.DecodeAudio(pkg.Bgm)
	if err != nil {
		fmt.Println("解码失败:", err)
		return
	}
	var sum float64
	var peak float64
	n := 0
	for _, ch := range dec.Channels {
		for _, v := range ch {
			f := float64(v)
			sum += f * f
			if a := math.Abs(f); a > peak {
				peak = a
			}
			n++
		}
	}
	rms := math.Sqrt(sum / float64(n))
	fmt.Printf("文件 %s\n", filepath.Base(os.Args[1]))
	fmt.Printf("采样率 %d  声道 %d  时长 %.3fs  样本数 %d\n", dec.SampleRate, len(dec.Channels), dec.Duration(), n)
	fmt.Printf("RMS %.6f (%.2f dBFS)  峰值 %.6f (%.2f dBFS)\n", rms, 20*math.Log10(rms), peak, 20*math.Log10(peak))
	// 左右声道差异，防止两声道被错误复制
	if len(dec.Channels) == 2 {
		l, r := dec.Channels[0], dec.Channels[1]
		diff, cnt := 0.0, 0
		for i := 0; i < len(l) && i < len(r); i++ {
			d := float64(l[i]) - float64(r[i])
			diff += d * d
			cnt++
		}
		fmt.Printf("LR 差异 RMS %.6f\n", math.Sqrt(diff/float64(cnt)))
	}
}