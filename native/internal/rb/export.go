package rb

import (
	"math"

	"rbeditor/internal/chart"
)

// CHART_ENTRY 难度 → 谱面条目名。
var CHART_ENTRY = map[chart.Difficulty]string{
	chart.Basic:   "note_bas",
	chart.Medium:  "note_med",
	chart.Hard:    "note_har",
	chart.Special: "note_spe",
}

// 客户端播放时音频起点固定后移 1500ms，所以 durationMs 不含这一段。
const clientLeadMs = 1500.0

// ProjectMeta 是工程元信息。
type ProjectMeta struct {
	Info  Info
	Cover []byte
}

// ExportOptions 是 exportPackage 的入参。
type ExportOptions struct {
	Raw        *RawEntries
	Audio      []byte
	Meta       ProjectMeta
	Charts     map[chart.Difficulty]*chart.ChartData
	Key        []byte
	DurationMs float64
}

// ExportPackage 基于导入的包 / 工程里保存的原始条目重新打包。
func ExportPackage(o ExportOptions) ([]byte, error) {
	entries := NewOrderedBytes()
	// 单 SPECIAL 包（只有 note_bas2/note_har2 本体，其它难度为空）：不把源包旧底稿 note_bas 原样带出去，
	// 也不写空谱面，否则游戏会多出空的 Basic/Medium/Hard。
	specialOnly := false
	if sp := o.Charts[chart.Special]; sp != nil && len(sp.Notes) > 0 {
		specialOnly = true
		for _, d := range []chart.Difficulty{chart.Basic, chart.Medium, chart.Hard} {
			if c := o.Charts[d]; c != nil && len(c.Notes) > 0 {
				specialOnly = false
				break
			}
		}
	}
	for _, name := range ENTRY_NAMES {
		if specialOnly && (name == "note_bas" || name == "note_med" || name == "note_har") {
			continue
		}
		if raw, ok := o.Raw.Get(name); ok && raw != nil {
			entries.Set(name, raw)
		}
	}

	for _, diff := range chart.DIFFS {
		c := o.Charts[diff]
		if specialOnly && diff != chart.Special {
			continue
		}
		entry, hasEntry := CHART_ENTRY[diff]
		if hasEntry != true {
			continue
		}
		if diff == chart.Special && o.Meta.Info.SpecialEntry != "" {
			// 保留源包 SPECIAL 条目名（note_bas2 / note_har2 / note_spe），游戏才能识别。
			entry = o.Meta.Info.SpecialEntry
		}
		_, rawHas := o.Raw.Get(entry)
		if (c == nil || len(c.Notes) == 0) && !rawHas {
			continue
		}
		if c == nil {
			c = chart.EmptyChart(150)
		}
		// 谱面 offset（时间 0 对应的音频毫秒）：5 代默认 1500 = 客户端固定提前量，不用补；
		// 6 代（v20）谱面没有客户端前导，时间直接对应音频时间（lead=0）。
		// offset 与对应 lead 不等时导出把这差值补进所有时间，游戏里的对齐才和编辑器一致。
		lead := clientLeadMs
		if c.Version == 20 {
			lead = 0
		}
		if delta := chart.ChartOffset(c) - lead; delta != 0 {
			c = chart.ShiftChart(c, delta)
		}
		end := 0.0
		for i := range c.Notes {
			n := &c.Notes[i]
			end = math.Max(end, n.Time+n.GetLongTime())
			if len(n.SlidePath) > 0 {
				end = math.Max(end, n.SlidePath[len(n.SlidePath)-1].Time)
			}
		}
		audioEnd := 0.0
		if o.DurationMs > 0 {
			audioEnd = o.DurationMs + lead
		}
		endTime := jsRound(math.Max(math.Max(end+2000, audioEnd), 1000))
		rbff, err := EncodeRbff(c, endTime)
		if err != nil {
			return nil, err
		}
		entries.Set(entry, encodeEntry(rbff, o.Key))
	}

	bpm := chart.BpmRangeFromCharts(o.Charts)
	info := o.Meta.Info.Clone()
	bpmMin := bpm.Min
	bpmMax := bpm.Max
	info.BpmMin = &bpmMin
	info.BpmMax = &bpmMax
	entries.Set("info", encodeEntry(BuildInfoXml(info), o.Key))

	if o.Meta.Cover != nil {
		small := ResizeCover(o.Meta.Cover, 512)
		big := ResizeCover(o.Meta.Cover, 1024)
		if small == nil {
			small = o.Meta.Cover
		}
		if big == nil {
			big = o.Meta.Cover
		}
		entries.Set("artwork", encodeEntry(small, o.Key))
		entries.Set("artwork2x", encodeEntry(big, o.Key))
	}

	if _, has := entries.Get("bgm"); !has && o.Audio != nil {
		entries.Set("bgm", encodeEntry(o.Audio, o.Key))
	}

	return ZipStore(entries), nil
}

// COPY_ONLY_ENTRIES 是源包里有、但工程里没有保存的条目（导出前提示用）。
var COPY_ONLY_ENTRIES = []string{"pre", "title_b", "title_b2x", "title_w", "title_w2x", "artist_b", "artist_b2x", "artist_w", "artist_w2x"}
