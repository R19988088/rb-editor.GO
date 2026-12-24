package rb

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"

	"rbeditor/internal/chart"
)

// LoadedProject 是 .rbproj 工程文件读取结果。
type LoadedProject struct {
	Meta      ProjectMeta
	Charts    map[chart.Difficulty]*chart.ChartData
	Audio     []byte
	AudioName *string
	Base      *OrderedBytes
	KeyName   string
}

// ProjectFileData 是迁移后的工程结构（始终包含三个难度）。
type ProjectFileData struct {
	Version   int
	Info      Info
	Charts    map[chart.Difficulty]*chart.ChartData
	AudioName *string
	KeyName   string
}

const (
	projCoverName = "cover.bin"
	projAudioName = "audio.bin"
	projJSONName  = "project.json"
	projBasePref  = "base/"
)

// Special 为可选字段：旧三难度工程不写入，保持与历史工程 JSON 兼容；只有存在 SPECIAL 谱面时才序列化。
type chartsJSON struct {
	Basic   chart.ChartData  `json:"Basic"`
	Medium  chart.ChartData  `json:"Medium"`
	Hard    chart.ChartData  `json:"Hard"`
	Special *chart.ChartData `json:"Special,omitempty"`
}

type projectFileJSON struct {
	Version int `json:"version"`
	Meta    struct {
		Info Info `json:"info"`
	} `json:"meta"`
	Charts    chartsJSON `json:"charts"`
	AudioName *string    `json:"audioName"`
	KeyName   string     `json:"keyName"`
}

// MarshalJSONNoEscape 与 JS JSON.stringify 对齐：不转义 < > &，末尾无换行。
func MarshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	if len(b) > 0 && b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	return b, nil
}

func chartsToJSON(charts map[chart.Difficulty]*chart.ChartData) chartsJSON {
	var out chartsJSON
	get := func(d chart.Difficulty) chart.ChartData {
		if c := charts[d]; c != nil {
			cp := *c
			if cp.Notes == nil {
				cp.Notes = []chart.MNote{}
			}
			if cp.Chains == nil {
				cp.Chains = [][]string{}
			}
			if cp.BpmEvents == nil {
				cp.BpmEvents = []chart.BpmEvent{}
			}
			if cp.Links == nil {
				cp.Links = []chart.Link{}
			}
			return cp
		}
		return *chart.EmptyChart(150)
	}
	out.Basic = get(chart.Basic)
	out.Medium = get(chart.Medium)
	out.Hard = get(chart.Hard)
	if c := charts[chart.Special]; c != nil && len(c.Notes) > 0 {
		sp := get(chart.Special)
		out.Special = &sp
	}
	return out
}

// SaveProjectFile 打工程包：谱面 + info + 音频 + 封面 + 原包条目。
func SaveProjectFile(meta ProjectMeta, charts map[chart.Difficulty]*chart.ChartData, audio []byte, audioName *string, base *OrderedBytes, keyName string) ([]byte, error) {
	var data projectFileJSON
	data.Version = 2
	data.Meta.Info = meta.Info
	data.Charts = chartsToJSON(charts)
	data.AudioName = audioName
	data.KeyName = keyName
	jsonBytes, err := MarshalJSONNoEscape(data)
	if err != nil {
		return nil, err
	}
	entries := NewOrderedBytes()
	entries.Set(projJSONName, jsonBytes)
	if meta.Cover != nil {
		entries.Set(projCoverName, meta.Cover)
	}
	if audio != nil {
		entries.Set(projAudioName, audio)
	}
	if base != nil {
		for _, name := range base.Keys {
			bytesVal := base.M[name]
			if len(bytesVal) > 0 {
				entries.Set(projBasePref+name, bytesVal)
			}
		}
	}
	return ZipStore(entries), nil
}

func rawIsNull(b []byte) bool {
	return len(b) == 0 || bytes.Equal(bytes.TrimSpace(b), []byte("null"))
}

func rawIsArray(b []byte) bool {
	t := bytes.TrimSpace(b)
	return len(t) > 0 && t[0] == '['
}

func rawIsObject(b []byte) bool {
	t := bytes.TrimSpace(b)
	return len(t) > 0 && t[0] == '{'
}

func parseRawNumber(b json.RawMessage) (float64, bool) {
	if len(b) == 0 {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, false
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func migrateChart(raw json.RawMessage) *chart.ChartData {
	out := &chart.ChartData{
		Notes:     []chart.MNote{},
		Chains:    [][]string{},
		BpmEvents: []chart.BpmEvent{},
		Links:     []chart.Link{},
		Version:   13,
		FlyTime:   2400,
	}
	if !rawIsObject(raw) {
		out.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
		return out
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		out.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
		return out
	}
	if r, ok := fields["notes"]; ok && rawIsArray(r) {
		var notes []chart.MNote
		if err := json.Unmarshal(r, &notes); err == nil && notes != nil {
			out.Notes = notes
		}
	}
	if r, ok := fields["chains"]; ok && rawIsArray(r) {
		var groups []json.RawMessage
		if err := json.Unmarshal(r, &groups); err == nil {
			chains := make([][]string, 0, len(groups))
			for _, g := range groups {
				if !rawIsArray(g) {
					continue
				}
				var ids []string
				if err := json.Unmarshal(g, &ids); err == nil {
					if ids == nil {
						ids = []string{}
					}
					chains = append(chains, ids)
				}
			}
			out.Chains = chains
		}
	}
	if r, ok := fields["bpmEvents"]; ok && rawIsArray(r) {
		var elems []json.RawMessage
		if err := json.Unmarshal(r, &elems); err == nil {
			evs := make([]chart.BpmEvent, 0, len(elems))
			for _, el := range elems {
				if !rawIsObject(el) {
					continue
				}
				var m map[string]json.RawMessage
				if err := json.Unmarshal(el, &m); err != nil {
					continue
				}
				tRaw, hasT := m["time"]
				bRaw, hasB := m["bpm"]
				if !hasT || !hasB {
					continue
				}
				t, okT := parseRawNumber(tRaw)
				bpm, okB := parseRawNumber(bRaw)
				if !okT || !okB {
					continue
				}
				evs = append(evs, chart.BpmEvent{Time: t, Bpm: bpm})
			}
			if len(evs) > 0 {
				out.BpmEvents = evs
			}
		}
	}
	if len(out.BpmEvents) == 0 {
		out.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
	}
	if r, ok := fields["links"]; ok && rawIsArray(r) {
		var elems []json.RawMessage
		if err := json.Unmarshal(r, &elems); err == nil {
			links := make([]chart.Link, 0, len(elems))
			for _, el := range elems {
				if !rawIsObject(el) {
					continue
				}
				var l struct {
					From string `json:"from"`
					To   string `json:"to"`
				}
				if err := json.Unmarshal(el, &l); err == nil && l.From != "" && l.To != "" {
					links = append(links, chart.Link{From: l.From, To: l.To})
				}
			}
			out.Links = links
		}
	}
	if r, ok := fields["version"]; ok {
		if v, ok := parseRawNumber(r); ok {
			out.Version = v
		}
	}
	if r, ok := fields["flyTime"]; ok {
		if v, ok := parseRawNumber(r); ok && v > 0 {
			out.FlyTime = v
		}
	}
	if r, ok := fields["offsetMs"]; ok {
		if v, ok := parseRawNumber(r); ok {
			vv := chart.ClampOffset(v)
			out.OffsetMS = &vv
		}
	} else if r, ok := fields["noteOffset"]; ok {
		// v2.2 曾把「谱面 offset」误存为 noteOffset（px，默认 62）。按用户确认的音频对齐语义，
		// 旧工程里改过的非默认值迁回音频 offset（ms）；默认 62 不迁移，保持默认 1500。
		if v, ok := parseRawNumber(r); ok && v != chart.DefaultNoteOffset {
			vv := chart.ClampOffset(v)
			out.OffsetMS = &vv
		}
	}
	return out
}

// MigrateProject 把任意版本的工程 JSON 迁到当前结构（缺字段补默认值）。
func MigrateProject(data []byte) (*ProjectFileData, error) {
	top := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(data)) > 0 && !rawIsNull(data) {
		if err := json.Unmarshal(data, &top); err != nil {
			return nil, err
		}
	}
	out := &ProjectFileData{
		Version: 2,
		Charts:  map[chart.Difficulty]*chart.ChartData{},
		KeyName: "K1",
	}
	if r, ok := top["meta"]; ok && rawIsObject(r) {
		var meta map[string]json.RawMessage
		if err := json.Unmarshal(r, &meta); err == nil {
			if infoRaw, ok := meta["info"]; ok && !rawIsNull(infoRaw) && rawIsObject(infoRaw) {
				var info Info
				if err := json.Unmarshal(infoRaw, &info); err == nil {
					out.Info = info
				}
			}
		}
	}
	var rawCharts map[string]json.RawMessage
	if r, ok := top["charts"]; ok && rawIsObject(r) {
		_ = json.Unmarshal(r, &rawCharts)
	}
	for _, d := range chart.DIFFS {
		if d == chart.Special {
			// 旧工程没有 Special 字段：不写入空难度，保持旧行为；有则迁移。
			if r, ok := rawCharts[string(d)]; ok && !rawIsNull(r) {
				out.Charts[d] = migrateChart(r)
			}
			continue
		}
		out.Charts[d] = migrateChart(rawCharts[string(d)])
	}
	if r, ok := top["audioName"]; ok && !rawIsNull(r) {
		var s string
		if err := json.Unmarshal(r, &s); err == nil {
			out.AudioName = &s
		}
	}
	if r, ok := top["keyName"]; ok {
		var s string
		if err := json.Unmarshal(r, &s); err == nil {
			switch s {
			case "K2":
				out.KeyName = "K2"
			case "", "plain":
				// 明文包（无加密层）
				out.KeyName = ""
			}
		}
	}
	return out, nil
}

// MigrateProjectObject 便于调用方直接传 Go 对象（测试 / 迁移工具）。
func MigrateProjectObject(v any) (*ProjectFileData, error) {
	b, err := MarshalJSONNoEscape(v)
	if err != nil {
		return nil, err
	}
	return MigrateProject(b)
}

// LoadProjectFile 读取 .rbproj 工程包。
func LoadProjectFile(data []byte) (*LoadedProject, error) {
	files, err := Unzip(data)
	if err != nil {
		return nil, err
	}
	jsonBytes, ok := files.Get(projJSONName)
	if !ok {
		return nil, errors.New("不是 .rbproj 工程文件")
	}
	proj, err := MigrateProject(jsonBytes)
	if err != nil {
		return nil, err
	}
	base := NewOrderedBytes()
	for _, name := range files.Keys {
		if len(name) <= len(projBasePref) || name[:len(projBasePref)] != projBasePref {
			continue
		}
		key := name[len(projBasePref):]
		if key != "" {
			v := files.M[name]
			base.Set(key, v)
		}
	}
	out := &LoadedProject{
		Meta:      ProjectMeta{Info: proj.Info},
		Charts:    proj.Charts,
		AudioName: proj.AudioName,
		Base:      base,
		KeyName:   proj.KeyName,
	}
	if c, ok := files.Get(projCoverName); ok {
		out.Meta.Cover = c
	}
	if a, ok := files.Get(projAudioName); ok {
		out.Audio = a
	}
	return out, nil
}
