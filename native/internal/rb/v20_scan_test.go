package rb

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rbeditor/internal/chart"
)

// TestScanV20Corpus 对真实 6 代 .rb 语料做字段级审计：统计 RBFF 版本、音符 type/flags、
// body 中未被解析器读取的字节、中段事件、chain 块与 SOP 表，确认 v20 解析是否覆盖语料中
// 实际出现的全部编码。默认跳过；设置 RB20_SCAN_DIR 指向 .rb 目录后运行：
//
//	RB20_SCAN_DIR="E:\下载\动感弹珠 rb 谱面\悠久还原" go test ./internal/rb -run TestScanV20Corpus -v
func TestScanV20Corpus(t *testing.T) {
	dir := os.Getenv("RB20_SCAN_DIR")
	if dir == "" {
		t.Skip("RB20_SCAN_DIR 未设置")
	}
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".rb") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) == 0 {
		t.Fatalf("扫描目录无 .rb: %s", dir)
	}
	sort.Strings(files)

	cnt := func() map[string]int { return map[string]int{} }
	add := func(m map[string]int, k string) { m[k]++ }
	incKey := func(m map[string]int, k string, v int) { m[fmt.Sprintf("%s=%d", k, v)]++ }

	versions := cnt()
	pkgErr := cnt()
	chartErr := cnt()
	charts := 0
	noteTypes := cnt()
	flagsByte := cnt()
	flagsHi := cnt() // body+13..15 是否非 0
	b8 := cnt()     // body+8 u16（v8+ 是 voFlag）
	b10 := cnt()    // body+10 u16
	b16 := cnt()    // body+16..23 是否含非 0 字节
	voByType := cnt()
	posByType := cnt()
	longByType := cnt()
	colorTop := cnt()
	stRef := cnt()
	flagByType := cnt()
	chainSeg := cnt()
	chainTimeMax := 0
	chainOther := cnt()
	evTypes := cnt()
	evFields := cnt()
	cpRoute := cnt()
	cpCount := cnt()
	reflectMax := 0
	cpSeqByParent := map[int]bool{}
	b16hex := cnt()
	b16v := cnt()
	hdrOther := cnt()
	vSamples := cnt()
	bodySamples := map[string]int{}
	_ = cpSeqByParent
	_ = b16hex
	bpmMin, bpmMax := math.Inf(1), 0.0

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("read %s: %v", f, err)
			continue
		}
		raw, err := Unzip(data)
		if err != nil {
			add(pkgErr, "unzip")
			continue
		}
		keyName, key, plainPkg, rbbot := detectEncryption(raw)
		if rbbot || (keyName == "" && !plainPkg) {
			add(pkgErr, "key")
			continue
		}
		add(pkgErr, "enc:"+keyName+fmt.Sprint(plainPkg))
		for _, ce := range chartEntries {
			blob, ok := raw.Get(ce.entry)
			if !ok {
				continue
			}
			plain, ok := decodeEntry(blob, key, plainPkg)
			if !ok {
				add(chartErr, "decode")
				continue
			}
			if len(plain) < 8 || string(plain[0:4]) != "RBFF" {
				add(chartErr, "sig")
				continue
			}
			ver := int(binary.LittleEndian.Uint32(plain[4:]))
			incKey(versions, "ver", ver)
			if _, err := ParseRbff(plain); err != nil {
				add(chartErr, err.Error())
				continue
			}
			if ver != 20 {
				continue
			}
			charts++
			le := binary.LittleEndian
			h8 := int(le.Uint32(plain[8:]))
			h12 := int(le.Uint32(plain[12:]))
			h34 := int(le.Uint16(plain[34:]))
			h40 := int(le.Uint16(plain[40:]))
			h42 := int(le.Uint16(plain[42:]))
			if h8 != 0 {
				add(hdrOther, fmt.Sprintf("h8=%d", h8))
			}
			if h12 != 0 {
				add(hdrOther, fmt.Sprintf("h12=%d", h12))
			}
			if h34 != 0 {
				add(hdrOther, fmt.Sprintf("h34=%d", h34))
			}
			if h40 != 0 || h42 != 0 {
				add(hdrOther, fmt.Sprintf("h40=%d,h42=%d", h40, h42))
			}
			bpm := math.Float32frombits(le.Uint32(plain[16:]))
			if float64(bpm) < bpmMin {
				bpmMin = float64(bpm)
			}
			if float64(bpm) > bpmMax {
				bpmMax = float64(bpm)
			}
			noteCount := int(le.Uint16(plain[28:]))
			eventCount := int(le.Uint16(plain[30:]))
			cpCountH := int(le.Uint16(plain[36:]))
			off := 44
			for i := 0; i < noteCount; i++ {
				startTime := int(int32(le.Uint32(plain[off:])))
				flyTime := int(int32(le.Uint32(plain[off+4:])))
				_ = startTime
				_ = flyTime
				fromNote := int(int16(le.Uint16(plain[off+10:])))
				reflectNum := int(int16(le.Uint16(plain[off+12:])))
				off += 14
				if reflectNum > reflectMax {
					reflectMax = reflectNum
				}
				off += 2 * reflectNum
				body := plain[off : off+24]
				sameTime := int(body[0])
				color := int(body[1])
				isTop := int(body[2])
				typ := int(body[3])
				longTime := int(int16(le.Uint16(body[4:])))
				position := int(int16(le.Uint16(body[6:])))
				v8 := int(le.Uint16(body[8:]))
				v10 := int(le.Uint16(body[10:]))
				fl := int(le.Uint32(body[12:]))
				flagByte := int(body[12])
				_ = fromNote
				incKey(noteTypes, "type", typ)
				incKey(flagsByte, "flagbyte", flagByte)
				if fl>>8 != 0 {
					add(flagsHi, fmt.Sprintf("hi=%#x(type=%d)", fl>>8, typ))
				}
				incKey(b8, fmt.Sprintf("t%d", typ), v8)
				incKey(b10, fmt.Sprintf("t%d", typ), v10)
				has := false
				for _, bb := range body[16:24] {
					if bb != 0 {
						has = true
					}
				}
				incKey(b16, fmt.Sprintf("t%d", typ), b2iScan(has))
				if has {
					u := binary.BigEndian.Uint64(body[16:24])
					incKey(b16hex, fmt.Sprintf("t%d", typ), 0)
					b16v[fmt.Sprintf("t%d %016x", typ, u)]++
					if len(bodySamples) < 24 && bodySamples[string(append([]byte(fmt.Sprintf("t%d ", typ)), body...))] == 0 {
						bodySamples[string(append([]byte(fmt.Sprintf("t%d ", typ)), body...))] = 1
					}
				}
				if v8 != 0 || v10 != 0 {
					vk := fmt.Sprintf("t%d v8=%d v10=%d same=%d flags=%#x", typ, v8, v10, sameTime, fl)
					vSamples[vk]++
				}
				if v8 != 0 {
					incKey(voByType, fmt.Sprintf("t%d", typ), v8)
				}
				incKey(posByType, fmt.Sprintf("t%d", typ), position)
				incKey(longByType, fmt.Sprintf("t%d", typ), b2iScan(longTime > 0))
				incKey(colorTop, fmt.Sprintf("c%d/top%d", color, isTop), 1)
				incKey(stRef, "st", sameTime)
				if fl != 0 {
					incKey(flagByType, fmt.Sprintf("t%d", typ), fl)
				}
				off += 24
				if fl&0x08 != 0 {
					seg := int(plain[off+4])
					tm := int(le.Uint16(plain[off+6:]))
					incKey(chainSeg, "seg", seg)
					if tm > chainTimeMax {
						chainTimeMax = tm
					}
					nz := ""
					for _, bb := range plain[off+8 : off+12] {
						if bb != 0 {
							nz = "nz"
						}
					}
					incKey(chainOther, "other", b2iScan(nz != ""))
					off += 12
				}
			}
			for i := 0; i < eventCount; i++ {
				ev := plain[off : off+36]
				typ := int(le.Uint16(ev[0:]))
				incKey(evTypes, "type", typ)
				// +2 .. +3: seq? +4 time, +8..+0xb, +0xc, +0x10 value
				k := typ
				if typ != 3 && typ != 4 {
					add(evFields, fmt.Sprintf("type%d raw=%x", k, ev))
				}
				// 非 BPM 事件里 value 非 0 的
				if typ != 3 {
					val := le.Uint32(ev[16:])
					if val != 0 {
						add(evFields, fmt.Sprintf("type%d value=%#x", typ, val))
					}
				}
				off += 36
			}
			for i := 0; i < cpCountH; i++ {
				route := int(int32(le.Uint32(plain[off+12:])))
				incKey(cpRoute, "route", route)
				off += 16
			}
			cpCount["cp:"+fmt.Sprint(cpCountH>0)]++
		}
	}
	t.Logf("files=%d charts(v20 ok)=%d bpm=[%.2f,%.2f]", len(files), charts, bpmMin, bpmMax)
	dump := func(title string, m map[string]int) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var sb strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&sb, "%s:%d ", k, m[k])
		}
		t.Logf("%s => %s", title, sb.String())
	}
	dump("pkgErr", pkgErr)
	dump("chartErr", chartErr)
	dump("versions", versions)
	dump("noteTypes", noteTypes)
	dump("flagsByte", flagsByte)
	dump("flagsHi", flagsHi)
	dump("body+8 by type", b8)
	dump("body+10 by type", b10)
	dump("body16..23 nonzero by type", b16)
	dump("header extra fields", hdrOther)
	dump("voFlag combos", vSamples)
	// body16..24 的取值：列出现次数最多的若干项
	type kv struct {
		k string
		v int
	}
	var b16list []kv
	for k, v := range b16v {
		b16list = append(b16list, kv{k, v})
	}
	sort.Slice(b16list, func(i, j int) bool { return b16list[i].v > b16list[j].v })
	if len(b16list) > 24 {
		b16list = b16list[:24]
	}
	for _, e := range b16list {
		t.Logf("body16..23 %s => %d", e.k, e.v)
	}
	n := 0
	for k := range bodySamples {
		t.Logf("body sample %x", k)
		if n++; n >= 8 {
			break
		}
	}
	dump("voFlag(u16@8) nonzero", voByType)
	dump("position by type", posByType)
	dump("longTime>0 by type", longByType)
	dump("color/top", colorTop)
	dump("sameTimeReflects", stRef)
	dump("nonzero flags(u32) by type", flagByType)
	dump("chain.seg", chainSeg)
	dump("chain.other nonzero", chainOther)
	t.Logf("reflectMax=%d chainTimeMax=%d", reflectMax, chainTimeMax)
	dump("event types", evTypes)
	dump("event anomalies", evFields)
	dump("SOP route", cpRoute)
	dump("SOP has", cpCount)
}

// TestRoundTripV20Corpus 全量往返：613 包 / 1839 张 v20 谱面 解析 → 编辑器模型 → 重新编码 → 再解析，
// 逐音符逐字段比对（type/pos/voFlag/flags/beatPhase/chain/reflect/sameTime/longTime）。默认跳过。
func TestRoundTripV20Corpus(t *testing.T) {
	dir := os.Getenv("RB20_SCAN_DIR")
	if dir == "" {
		t.Skip("RB20_SCAN_DIR 未设置")
	}
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".rb") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	le := binary.LittleEndian
	bad := 0
	checked := 0
	chainDrift := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		raw, err := Unzip(data)
		if err != nil {
			continue
		}
		keyName, key, plainPkg, _ := detectEncryption(raw)
		if keyName == "" && !plainPkg {
			continue
		}
		for _, ce := range chartEntries {
			blob, ok := raw.Get(ce.entry)
			if !ok {
				continue
			}
			plain, ok := decodeEntry(blob, key, plainPkg)
			if !ok || len(plain) < 44 || string(plain[:4]) != "RBFF" || le.Uint32(plain[4:]) != 20 {
				continue
			}
			c1, err := ParseRbff(plain)
			if err != nil {
				t.Errorf("%s/%s parse: %v", filepath.Base(f), ce.entry, err)
				continue
			}
			notes1 := ChartToNotes(c1, 1)
			c2 := chart.EmptyChart(150)
			c2.Version = 20
			c2.Notes = notes1
			c2.Chains = ChartChains(c1)
			c2.Links = ChartLinks(c1)
			var bp []chart.BpmEvent
			for _, b := range c1.Bpms {
				bp = append(bp, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
			}
			c2.BpmEvents = chart.BpmEventsFromChart(c1.Bpm, bp)
			out, err := EncodeRbff(c2, float64(c1.EndTime))
			if err != nil {
				t.Errorf("%s/%s encode: %v", filepath.Base(f), ce.entry, err)
				continue
			}
			c3, err := ParseRbff(out)
			if err != nil {
				t.Errorf("%s/%s reparse: %v", filepath.Base(f), ce.entry, err)
				continue
			}
			checked++
			if c1.EndTime != c3.EndTime {
				t.Errorf("%s/%s endTime %d != %d", filepath.Base(f), ce.entry, c1.EndTime, c3.EndTime)
			}
			// BPM 时间线：以编辑器视图（BpmEventsFromChart）比对，因为导出会把 t=0 事件并入谱面头。
			tl1 := timelineOf(c1)
			tl3 := timelineOf(c3)
			if len(tl1) != len(tl3) {
				t.Errorf("%s/%s bpm timeline %d != %d\n src=%+v\n out=%+v", filepath.Base(f), ce.entry, len(tl1), len(tl3), tl1, tl3)
			} else {
				for i := range tl1 {
					if tl1[i].Time != tl3[i].Time || math.Abs(tl1[i].Bpm-tl3[i].Bpm) > 1e-3 {
						t.Errorf("%s/%s bpm[%d] %+v != %+v", filepath.Base(f), ce.entry, i, tl1[i], tl3[i])
					}
				}
			}
			if len(c1.Notes) != len(c3.Notes) {
				t.Errorf("%s/%s note count %d != %d", filepath.Base(f), ce.entry, len(c1.Notes), len(c3.Notes))
				continue
			}
			for i := range c1.Notes {
				a, b := c1.Notes[i], c3.Notes[i]
				// 随机轨（v20 负 position / >6）编辑器模型 Random=true，导出时写回 -1（编码器 IsRandom 分支），原值保留。
				if a.StartTime != b.StartTime || a.FlyTime != b.FlyTime || a.HitTime != b.HitTime || a.Type != b.Type || a.Position != b.Position ||
					a.Color != b.Color || a.IsTop != b.IsTop || a.LongTime != b.LongTime || a.SameTimeReflects != b.SameTimeReflects ||
					a.VoFlag != b.VoFlag || a.Flags != b.Flags || a.BeatPhase != b.BeatPhase || a.FromNote != b.FromNote || a.Number != b.Number {
					if bad++; bad < 15 {
						t.Logf("DIFF %s/%s note#%d\n  src=%+v\n  out=%+v", filepath.Base(f), ce.entry, i, a, b)
					}
					break
				}
				if len(a.Reflect) != len(b.Reflect) {
					t.Errorf("%s/%s note#%d reflect len", filepath.Base(f), ce.entry, i)
					break
				}
				for k := range a.Reflect {
					if a.Reflect[k] != b.Reflect[k] {
						t.Errorf("%s/%s note#%d reflect[%d]=%d!=%d", filepath.Base(f), ce.entry, i, k, a.Reflect[k], b.Reflect[k])
					}
				}
				if (a.Chain == nil) != (b.Chain == nil) {
					t.Errorf("%s/%s note#%d chain nil mismatch src=%+v out=%+v", filepath.Base(f), ce.entry, i, a.Chain, b.Chain)
					break
				}
				if a.Chain != nil {
					// chain.Time（距下一颗的毫秒数）原谱由浮点时刻取整得到，整数化后允许 ±1ms 漂移。
					x, y := *a.Chain, *b.Chain
					if x.Time-y.Time > 1 || y.Time-x.Time > 1 || x.Time != y.Time {
						chainDrift++
					}
					x.Time, y.Time = 0, 0
					if x != y {
						t.Errorf("%s/%s note#%d chain %+v != %+v", filepath.Base(f), ce.entry, i, *a.Chain, *b.Chain)
						break
					}
				}
			}
		}
	}
	t.Logf("roundtrip checked=%d bad=%d chainTime±1ms=%d", checked, bad, chainDrift)
	if bad != 0 {
		t.Fatalf("roundtrip diffs=%d", bad)
	}
}

func timelineOf(c *RbChart) []chart.BpmEvent {
	var bp []chart.BpmEvent
	for _, b := range c.Bpms {
		bp = append(bp, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
	}
	return chart.BpmEventsFromChart(c.Bpm, bp)
}

func b2iScan(b bool) int {
	if b {
		return 1
	}
	return 0
}