package ui

import (
	"math"
	"strconv"

	"rbeditor/internal/audio"
	"rbeditor/internal/render"
)

// v3.57：编辑器音频波形显示优化。
//   - 数据：使用 audio.BuildDisplayWaveform 生成的 0.5ms/桶高分辨率包络（waveformHi），
//     不改变 State.Waveform（10ms 桶，参与 oracle 与工程数据）。
//   - 渲染：把时间轴切成固定物理高度的位图块（每块覆盖一段毫秒，逐物理扫描线求包络并直接
//     写 RGBA 像素），滚动/播放时每帧只需若干次 DrawImage，且仅在跨越块边界时重建一块位图；
//     取代原先按 10ms 桶逐条 FillRect（每桶高 1.5–6px、阶梯粗线、每帧数百次 D2D 调用）。

const (
	waveChunkH     = 384 // 每块位图的物理像素高度
	waveChunkPad   = 2   // 上下各多栅格化的像素数，避免相邻块线性采样时出现透明缝
	waveChunkSlots = 10  // 每个区域保留的块槽数（按 LRU 复用，同名 PutImage 覆盖释放旧位图）
)

// waveformHi 是高分辨率显示波形：data 交替存放每桶 [min,max]，时间范围覆盖整段已解码音频
// （含 1500ms 客户端提前量），与 legacy 波形共用同一时间→屏幕映射。
type waveformHi struct {
	data        []float32
	durationMs  float64
	buckets     int
	msPerBucket float64
}

func newWaveformHi(wf *audio.Waveform) *waveformHi {
	if wf == nil || wf.Duration <= 0 || len(wf.Data) < 2 {
		return nil
	}
	n := len(wf.Data) / 2
	if n <= 0 {
		return nil
	}
	durMs := wf.Duration * 1000
	return &waveformHi{
		data:        wf.Data,
		durationMs:  durMs,
		buckets:     n,
		msPerBucket: durMs / float64(n),
	}
}

// envelopeAt 返回 tMs 处的 [min,max] 包络（在相邻桶中心之间线性插值，边界外视为静音）。
func (w *waveformHi) envelopeAt(tMs float64) (float32, float32) {
	if w == nil || w.buckets <= 0 || tMs < 0 || tMs > w.durationMs {
		return 0, 0
	}
	pos := tMs/w.msPerBucket - 0.5
	if pos <= 0 {
		return w.data[0], w.data[1]
	}
	i0 := int(math.Floor(pos))
	if i0 >= w.buckets-1 {
		last := (w.buckets - 1) * 2
		return w.data[last], w.data[last+1]
	}
	frac := float32(pos - float64(i0))
	base := i0 * 2
	mn := w.data[base] + (w.data[base+2]-w.data[base])*frac
	mx := w.data[base+1] + (w.data[base+3]-w.data[base+1])*frac
	if mx < mn {
		mx = mn
	}
	return mn, mx
}

type waveChunkVer struct {
	wf    *waveformHi
	spec  *BandAnalysis
	px    float64
	ds    float32
	wPhys int
}

type waveChunkSlot struct {
	used    bool
	ver     waveChunkVer
	k       int
	name    string
	lastUse uint64
	buf     []byte // 复用预乘 BGRA 像素缓冲，避免每次跨块重建都分配/拷贝/GC
}

type waveCache struct {
	slots [3][waveChunkSlots]waveChunkSlot
	frame uint64
}

// resetWaveCache 释放所有缓存块位图（换音频 / 清空音频时调用）。
func (a *App) resetWaveCache() {
	cache := &a.waveCache
	for ri := range cache.slots {
		for si := range cache.slots[ri] {
			slot := &cache.slots[ri][si]
			if slot.name != "" && a.r != nil {
				a.r.RemoveImage(slot.name)
			}
			*slot = waveChunkSlot{}
		}
	}
	cache.frame = 0
}

// spectrumRowColor 返回 tMs 时刻的波形颜色（与 bucketColor 同一套频谱帧映射，但保留原始 8bit RGB
// 不再 4bit 量化；默认绿色与 legacy 相同 alpha 0.59）。
func spectrumRowColor(spec *BandAnalysis, tMs float64) (uint8, uint8, uint8, uint8) {
	if spec != nil && spec.Frames > 0 && spec.HopSeconds > 0 && len(spec.Color) >= 3 {
		tSec := tMs / 1000
		frame := int(math.Round(tSec / spec.HopSeconds))
		if frame < 0 {
			frame = 0
		}
		if frame >= spec.Frames {
			frame = spec.Frames - 1
		}
		idx := frame * 3
		if idx >= 0 && idx+2 < len(spec.Color) {
			clamp := func(v int) uint8 {
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v)
			}
			return clamp(spec.Color[idx]), clamp(spec.Color[idx+1]), clamp(spec.Color[idx+2]), 128
		}
	}
	return 0, 100, 0, 150
}

// rasterWaveChunk 把第 k 块（时间范围 [k*spanMs,(k+1)*spanMs)，上下各多 waveChunkPad 行）
// 栅格化进 rgba（直通 RGBA，宽 w 像素）。msPerRow 是每个物理像素行对应的时间。
// 每行取该行时间区间内的 min/max 包络，在水平方向 1 物理像素精度地填充，形成平滑的细线包络。
func rasterWaveChunk(rgba []byte, w int, k int, spanMs, msPerRow float64, wf *waveformHi, spec *BandAnalysis) {
	rasterWaveChunkTo(rgba, w, k, spanMs, msPerRow, wf, spec, false)
}

// rasterWaveChunkPremultipliedBGRA 与 rasterWaveChunk 栅格化结果完全一致，但直接输出
// 预乘 BGRA，供波形缓存上传 GPU 时零拷贝、零逐像素转换使用。
func rasterWaveChunkPremultipliedBGRA(rgba []byte, w int, k int, spanMs, msPerRow float64, wf *waveformHi, spec *BandAnalysis) {
	rasterWaveChunkTo(rgba, w, k, spanMs, msPerRow, wf, spec, true)
}

func rasterWaveChunkTo(rgba []byte, w int, k int, spanMs, msPerRow float64, wf *waveformHi, spec *BandAnalysis, premulBGRA bool) {
	if w <= 0 || len(rgba) < w*4 || wf == nil || spanMs <= 0 || msPerRow <= 0 {
		return
	}
	h := len(rgba) / (w * 4)
	clear(rgba)
	topEdge := float64(k+1)*spanMs + float64(waveChunkPad)*msPerRow
	half := float64(w) / 2
	for r := 0; r < h; r++ {
		tc := topEdge - (float64(r)+0.5)*msPerRow
		mn0, mx0 := wf.envelopeAt(tc - 0.5*msPerRow)
		mn1, mx1 := wf.envelopeAt(tc + 0.5*msPerRow)
		mn, mx := mn0, mx0
		if mn1 < mn {
			mn = mn1
		}
		if mx1 > mx {
			mx = mx1
		}
		if mn < -1 {
			mn = -1
		}
		if mx > 1 {
			mx = 1
		}
		if mx < mn {
			mx = mn
		}
		if mn == 0 && mx == 0 {
			continue
		}
		xl := int(math.Round(half - float64(mx)*half))
		xr := int(math.Round(half - float64(mn)*half))
		if xr <= xl {
			xr = xl + 1
		}
		if xl < 0 {
			xl = 0
		}
		if xl > w-1 {
			xl = w - 1
		}
		if xr > w {
			xr = w
		}
		if xr <= xl {
			xr = xl + 1
			if xr > w {
				xr = w
				xl = w - 1
			}
		}
		cr, cg, cb, ca := spectrumRowColor(spec, tc)
		row := rgba[r*w*4:]
		if premulBGRA {
			// 直接写预乘 BGRA，避免上传前整块逐像素转换（大块 1MB+ 每帧拷贝/分配）。
			a32 := uint32(ca)
			pr := uint8((uint32(cr)*a32 + 127) / 255)
			pg := uint8((uint32(cg)*a32 + 127) / 255)
			pb := uint8((uint32(cb)*a32 + 127) / 255)
			for x := xl; x < xr; x++ {
				p := row[x*4:]
				p[0], p[1], p[2], p[3] = pb, pg, pr, ca
			}
		} else {
			for x := xl; x < xr; x++ {
				p := row[x*4:]
				p[0], p[1], p[2], p[3] = cr, cg, cb, ca
			}
		}
	}
}

// drawWaveRegionCached 用分块位图缓存绘制区域 [x0,x1] 的波形（以区域中心为轴对称展开）。
// 时间→屏幕映射与 legacy 完全一致：y(T) = bodyT + (tRef + (h-62)/px - T) * px，
// 其中 tRef = Now + Lead + Delay；调用方负责裁剪。
func (a *App) drawWaveRegionCached(c *canvas, g stageGeom, region int, x0, x1 float32) {
	wf := a.waveHi
	if wf == nil || wf.buckets <= 0 || wf.durationMs <= 0 || x1 <= x0 {
		return
	}
	h := g.bodyHState
	if h <= 0 {
		return
	}
	px := a.pxPerMs()
	if px <= 0 {
		return
	}
	ds := g.fs * c.scale
	if ds <= 0 {
		ds = 1
	}
	// 位图按目标物理像素 1:1 生成（设计坐标 1px = ds 物理像素）。
	wPhys := int(math.Round(float64(x1-x0) * float64(ds)))
	if wPhys < 1 {
		return
	}
	pxPhys := px * float64(ds)
	spanMs := float64(waveChunkH) / pxPhys // 一块覆盖的毫秒数
	if spanMs <= 0 {
		return
	}
	tRef := a.State.Now + a.State.Lead + a.State.Delay
	base := float64(h - 62)
	tTop := tRef + base/px
	tBot := tTop - float64(h)/px
	kStart := int(math.Floor(tBot / spanMs))
	kEnd := int(math.Floor(tTop / spanMs))
	if kStart < 0 {
		kStart = 0
	}
	maxK := int(math.Floor((wf.durationMs - 1e-6) / spanMs))
	if maxK < 0 {
		maxK = 0
	}
	if kEnd > maxK {
		kEnd = maxK
	}
	if kEnd < kStart {
		return
	}

	ver := waveChunkVer{wf: wf, spec: a.State.Spectrum, px: px, ds: ds, wPhys: wPhys}
	cache := &a.waveCache
	cache.frame++
	seq := cache.frame
	slots := &cache.slots[region]

	hPhys := waveChunkH + 2*waveChunkPad
	msPerRow := 1 / pxPhys
	xL := float32(math.Round(float64(x0)*float64(ds))) / ds
	wDesign := float32(float64(wPhys) / float64(ds))
	totalDesignH := float32(float64(hPhys) / float64(ds))
	snapY := func(y float32) float32 {
		return float32(math.Round(float64(y)*float64(ds))) / ds
	}
	padDesign := float32(float64(waveChunkPad) / float64(ds))

	for k := kEnd; k >= kStart; k-- {
		idx := -1
		for i := range slots {
			if slots[i].used && slots[i].ver == ver && slots[i].k == k {
				idx = i
				break
			}
		}
		if idx < 0 {
			victim := -1
			var oldest uint64 = math.MaxUint64
			for i := range slots {
				if !slots[i].used || slots[i].ver != ver {
					victim = i
					break
				}
				if slots[i].lastUse < oldest {
					oldest = slots[i].lastUse
					victim = i
				}
			}
			if victim < 0 {
				continue
			}
			slot := &slots[victim]
			if slot.name == "" {
				slot.name = "wavecache/r" + strconv.Itoa(region) + "s" + strconv.Itoa(victim)
			}
			need := wPhys * hPhys * 4
			buf := slot.buf
			if cap(buf) < need {
				buf = make([]byte, need)
			} else {
				buf = buf[:need]
			}
			rasterWaveChunkPremultipliedBGRA(buf, wPhys, k, spanMs, msPerRow, wf, ver.spec)
			slot.buf = buf
			c.r.PutImagePremultipliedBGRA(slot.name, wPhys, hPhys, buf)
			slot.used = true
			slot.ver = ver
			slot.k = k
			slot.lastUse = seq
			idx = victim
		} else {
			slots[idx].lastUse = seq
		}
		if idx < 0 {
			continue
		}
		yTop := snapY(g.bodyT+float32((tTop-float64(k+1)*spanMs)*px)) - padDesign
		dst := render.Rect{L: xL, T: yTop, R: xL + wDesign, B: yTop + totalDesignH}
		c.r.DrawImageExact(slots[idx].name, dst)
	}
}
