// 音频起始段体检：打印前若干秒的逐秒 RMS 与波形前若干个采样，用于判断“画布开头没有波形”是否为静音。
// 用法：go run ./parity/audioramp <rb> [秒数]
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"

	"rbeditor/internal/audio"
	"rbeditor/internal/rb"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：audioramp <rb> [秒数]")
		return
	}
	secs := 8
	if len(os.Args) > 2 {
		if v, err := strconv.Atoi(os.Args[2]); err == nil {
			secs = v
		}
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
	loaded, err := audio.PrepareAudio(p.Bgm)
	if err != nil {
		fmt.Println("音频解码失败:", err)
		return
	}
	dec := loaded.Decoded
	fmt.Printf("解码 %.3fs  %d Hz  %d ch  歌曲时长(显示) %.3fs\n", dec.Duration(), dec.SampleRate, len(dec.Channels), loaded.DurationMS/1000)
	ch := dec.Channels[0]
	sr := dec.SampleRate
	for s := 0; s < secs; s++ {
		a, b := s*sr, (s+1)*sr
		if a >= len(ch) {
			break
		}
		if b > len(ch) {
			b = len(ch)
		}
		sum, peak := 0.0, 0.0
		for _, v := range ch[a:b] {
			f := float64(v)
			sum += f * f
			if math.Abs(f) > peak {
				peak = math.Abs(f)
			}
		}
		rms := math.Sqrt(sum / float64(b-a))
		fmt.Printf("  %2d–%2ds  RMS=%7.2f 峰值=%7.2f\n", s, s+1, rms, peak)
	}
	if loaded.Waveform != nil && len(loaded.Waveform.Data) > 0 {
		n := 40
		if len(loaded.Waveform.Data) < n {
			n = len(loaded.Waveform.Data)
		}
		fmt.Printf("波形前 %d 列：%v\n", n, loaded.Waveform.Data[:n])
	}
}