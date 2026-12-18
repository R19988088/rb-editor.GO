package audio

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

type oracleFile struct {
	Cases map[string]struct {
		SR       int `json:"sr"`
		N        int `json:"n"`
		Buckets  int `json:"buckets"`
		Factor   int `json:"factor"`
		Waveform *struct {
			Data     []float64 `json:"data"`
			Duration float64   `json:"duration"`
		} `json:"waveform"`
		MonoLength int `json:"monoLength"`
		Spectrum   struct {
			HopSeconds float64   `json:"hopSeconds"`
			Frames     int       `json:"frames"`
			Color      []int     `json:"color"`
			Energy     []float64 `json:"energy"`
			Reference  float64   `json:"reference"`
		} `json:"spectrum"`
	} `json:"cases"`
}

// oracleSamples 逐位复刻 ts-audio-oracle.test.ts 的 makeSamples。
func oracleSamples(n, sr int) []float32 {
	s := make([]float32, n)
	x := uint32(123456789)
	sqPeriod := sr / 110
	if sqPeriod < 1 {
		sqPeriod = 1
	}
	for i := 0; i < n; i++ {
		x = uint32(uint64(x)*1664525 + 1013904223)
		noise := (float64(x)/4294967296.0)*2 - 1
		sq := -0.5
		if (i/sqPeriod)%2 == 0 {
			sq = 0.6
		}
		tone := math.Sin((2*math.Pi*180*float64(i))/float64(sr)) * 0.2
		s[i] = float32(noise*0.45 + sq*0.35 + tone)
	}
	return s
}

func TestOracleWaveformAndSpectrum(t *testing.T) {
	path := `..\..\parity\p3\fixtures\audio-oracle.json`
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取夹具失败（可重新运行 native/parity/p3/ts-audio-oracle.test.ts 生成）: %v", err)
	}
	var of oracleFile
	if err := json.Unmarshal(raw, &of); err != nil {
		t.Fatalf("解析夹具失败: %v", err)
	}
	if len(of.Cases) == 0 {
		t.Fatal("夹具有 0 个用例")
	}
	for name, c := range of.Cases {
		c := c
		t.Run(name, func(t *testing.T) {
			samples := oracleSamples(c.N, c.SR)

			if c.Waveform != nil {
				wf := BuildWaveform(samples, c.SR, c.Buckets)
				if wf == nil {
					t.Fatalf("BuildWaveform 返回 nil")
				}
				if len(wf.Data) != len(c.Waveform.Data) {
					t.Fatalf("waveform 长度不一致: got %d want %d", len(wf.Data), len(c.Waveform.Data))
				}
				exact := 0
				for i, want := range c.Waveform.Data {
					got := wf.Data[i]
					if math.Float32bits(got) != math.Float32bits(float32(want)) {
						if math.Abs(float64(got)-want) > 1e-6 {
							t.Fatalf("waveform[%d] got %v want %v", i, got, want)
						}
					} else {
						exact++
					}
				}
				t.Logf("waveform %d values, %d bit-exact", len(wf.Data), exact)
				if math.Abs(wf.Duration-c.Waveform.Duration) > 1e-12 {
					t.Fatalf("waveform duration got %v want %v", wf.Duration, c.Waveform.Duration)
				}
			}

			factor := int(jsRound(float64(c.SR) / 12000.0))
			if factor < 1 {
				factor = 1
			}
			if factor != c.Factor {
				t.Fatalf("factor got %d want %d", factor, c.Factor)
			}
			mono := Downsample(samples, factor)
			if len(mono) != c.MonoLength {
				t.Fatalf("downsample 长度 got %d want %d", len(mono), c.MonoLength)
			}
			spec := AnalyzeBands(mono, float64(c.SR)/float64(factor))
			if spec.Frames != c.Spectrum.Frames {
				t.Fatalf("frames got %d want %d", spec.Frames, c.Spectrum.Frames)
			}
			if math.Abs(spec.HopSeconds-c.Spectrum.HopSeconds) > 1e-12 {
				t.Fatalf("hopSeconds got %v want %v", spec.HopSeconds, c.Spectrum.HopSeconds)
			}
			if len(spec.Color) != len(c.Spectrum.Color) {
				t.Fatalf("color 长度 got %d want %d", len(spec.Color), len(c.Spectrum.Color))
			}
			colorMismatch := 0
			for i, want := range c.Spectrum.Color {
				if int(spec.Color[i]) != want {
					colorMismatch++
					if colorMismatch <= 5 {
						t.Errorf("color[%d] got %d want %d", i, spec.Color[i], want)
					}
				}
			}
			maxDiff := 0.0
			for i, want := range c.Spectrum.Energy {
				d := math.Abs(float64(spec.Energy[i]) - want)
				if d > maxDiff {
					maxDiff = d
				}
			}
			if maxDiff > 1e-4 {
				t.Fatalf("energy 最大偏差 %g 超过容差", maxDiff)
			}
			refDiff := math.Abs(spec.Reference - c.Spectrum.Reference)
			if refDiff > 1e-5*math.Max(1, c.Spectrum.Reference) {
				t.Fatalf("reference got %v want %v", spec.Reference, c.Spectrum.Reference)
			}
			t.Logf("spectrum frames=%d colorMismatch=%d maxEnergyDiff=%g ref=%v (want %v) refDiff=%g",
				spec.Frames, colorMismatch, maxDiff, spec.Reference, c.Spectrum.Reference, refDiff)
		})
	}
}
