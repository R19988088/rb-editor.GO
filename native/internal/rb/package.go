package rb

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"rbeditor/internal/chart"
)

// Levels 是三个难度的等级。
type Levels struct {
	Basic  float64 `json:"basic"`
	Medium float64 `json:"medium"`
	Hard   float64 `json:"hard"`
}

// Info 是 info plist 的字段（对应上游 RbInfo，全部可选，nil 表示该键不存在）。
type Info struct {
	ID          *float64 `json:"id,omitempty"`
	Title       *string  `json:"title,omitempty"`
	TitleHira   *string  `json:"titleHira,omitempty"`
	TitleRoman  *string  `json:"titleRoman,omitempty"`
	Artist      *string  `json:"artist,omitempty"`
	ArtistHira  *string  `json:"artistHira,omitempty"`
	ArtistRoman *string  `json:"artistRoman,omitempty"`
	BpmMin      *float64 `json:"bpmMin,omitempty"`
	BpmMax      *float64 `json:"bpmMax,omitempty"`
	Levels      *Levels  `json:"levels,omitempty"`
}

// Clone 深拷贝 Info。
func (in Info) Clone() Info {
	out := in
	if in.Title != nil {
		v := *in.Title
		out.Title = &v
	}
	if in.TitleHira != nil {
		v := *in.TitleHira
		out.TitleHira = &v
	}
	if in.TitleRoman != nil {
		v := *in.TitleRoman
		out.TitleRoman = &v
	}
	if in.Artist != nil {
		v := *in.Artist
		out.Artist = &v
	}
	if in.ArtistHira != nil {
		v := *in.ArtistHira
		out.ArtistHira = &v
	}
	if in.ArtistRoman != nil {
		v := *in.ArtistRoman
		out.ArtistRoman = &v
	}
	if in.ID != nil {
		v := *in.ID
		out.ID = &v
	}
	if in.BpmMin != nil {
		v := *in.BpmMin
		out.BpmMin = &v
	}
	if in.BpmMax != nil {
		v := *in.BpmMax
		out.BpmMax = &v
	}
	if in.Levels != nil {
		lv := *in.Levels
		out.Levels = &lv
	}
	return out
}

// Str 取字符串字段（nil → ""）。
func Str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// TitleStr 等为界面提供的便捷读取。
func (in Info) TitleStr() string  { return Str(in.Title) }
func (in Info) ArtistStr() string { return Str(in.Artist) }

// RbPackage 是 .rb 歌曲包读取结果。
type RbPackage struct {
	Info       Info
	Charts     map[chart.Difficulty]*RbChart
	KeyName    string // "K1" / "K2"；明文包为空
	Plain      bool   // 条目未加密（明文包）
	Bgm        []byte
	Raw        *OrderedBytes
	Cover      []byte
	EntryNames []string
}

var chartEntries = []struct {
	diff  chart.Difficulty
	entry string
}{
	{chart.Basic, "note_bas"},
	{chart.Medium, "note_med"},
	{chart.Hard, "note_har"},
}

func isRbff(b []byte) bool {
	return len(b) > 4 && b[0] == 0x52 && b[1] == 0x42 && b[2] == 0x46 && b[3] == 0x46
}

// ── 极简 plist 读取（对应 DOMParser + querySelector("plist > dict") 的平铺读取）──

func readTextContent(dec *xml.Decoder) string {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			sb.Write(t)
		}
	}
	return sb.String()
}

func parsePlistDict(xmlStr string) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(strings.NewReader(xmlStr))
	dec.Strict = false
	// 找到 plist 的直接子 dict
	foundDict := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local == "plist" {
			break
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "dict" {
				foundDict = true
			}
		case xml.EndElement:
			if foundDict {
				return out
			}
		}
		if foundDict {
			break
		}
		// 非 dict 的其它 plist 内容跳过
		if se, ok := tok.(xml.StartElement); ok {
			_ = readTextContent(dec)
			_ = se
		}
	}
	// 逐个子元素遍历 dict（对应 Array.from(dict.children)）
	haveKey := false
	pendingKey := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.EndElement:
			if t.Name.Local == "dict" {
				return out
			}
		case xml.StartElement:
			if t.Name.Local == "key" {
				pendingKey = readTextContent(dec)
				haveKey = true
			} else if haveKey {
				out[pendingKey] = readTextContent(dec)
				haveKey = false
			} else {
				_ = readTextContent(dec)
			}
		}
	}
}

// jsParseInt 复刻 parseInt(s, 10)：跳过前导空白，取可选符号 + 数字前缀。
func jsParseInt(s string) float64 {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	i := 0
	sign := 1.0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		if s[i] == '-' {
			sign = -1
		}
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return math.NaN()
	}
	v, err := strconv.ParseFloat(s[start:i], 64)
	if err != nil {
		return math.NaN()
	}
	return sign * v
}

// ParseInfo 只解析平铺的 <key>/<value> 结构，遇到嵌套结构按键跳过。
func ParseInfo(xmlStr string) Info {
	out := parsePlistDict(xmlStr)
	if len(out) == 0 && !strings.Contains(xmlStr, "dict") {
		return Info{}
	}
	num := func(k string) *float64 {
		v, ok := out[k]
		if !ok || v == "" {
			return nil
		}
		n := jsParseInt(v)
		return &n
	}
	str := func(k string) *string {
		v, ok := out[k]
		if !ok {
			return nil
		}
		return &v
	}
	info := Info{
		ID:          num("ID"),
		Title:       str("MusicName"),
		TitleHira:   str("MusicNameHira"),
		TitleRoman:  str("MusicNameRoman"),
		Artist:      str("ArtistName"),
		ArtistHira:  str("ArtistNameHira"),
		ArtistRoman: str("ArtistNameRoman"),
		BpmMin:      num("BpmMin"),
		BpmMax:      num("BpmMax"),
	}
	lv := Levels{}
	if v := num("Basic"); v != nil {
		lv.Basic = *v
	}
	if v := num("Medium"); v != nil {
		lv.Medium = *v
	}
	if v := num("Hard"); v != nil {
		lv.Hard = *v
	}
	info.Levels = &lv
	return info
}

// ErrRbhotEncrypted 表示包使用 RBHOT 私有容器（"=RBHOT=" 头），算法未公开。
var ErrRbhotEncrypted = errors.New("该 .rb 使用 RBHOT 私有加密容器（=RBHOT= 头），算法未公开。请改用未加密的同名谱包（通常在去掉 (Encrypt) 的目录里）")

// LoadRbPackage 读取 .rb 歌曲包：ZIP → 判定编码方式 → 解出 info / RBFF 谱面 / 音频 / 封面。
// 支持官方加密（K1 / K2）与未加密的明文包。
func LoadRbPackage(data []byte) (*RbPackage, error) {
	raw, err := Unzip(data)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(raw.Keys))
	for _, n := range raw.Keys {
		if !strings.HasSuffix(n, "/") {
			names = append(names, n)
		}
	}

	keyName, key, plainPkg, rbbot := detectEncryption(raw)
	switch {
	case rbbot:
		return nil, ErrRbhotEncrypted
	case keyName == "" && !plainPkg:
		return nil, errors.New("没有匹配的 key，可能不是 RB plus 的 .rb 包")
	}

	entries := map[string][]byte{}
	for _, name := range names {
		blob, _ := raw.Get(name)
		if plain, ok := decodeEntry(blob, key, plainPkg); ok {
			entries[name] = plain
		}
	}

	charts := map[chart.Difficulty]*RbChart{}
	for _, ce := range chartEntries {
		if d, ok := entries[ce.entry]; ok {
			if parsed, err := ParseRbff(d); err == nil {
				charts[ce.diff] = parsed
			}
		}
	}

	info := Info{}
	if d, ok := entries["info"]; ok {
		info = ParseInfo(string(d))
	}

	sortedNames := append([]string{}, names...)
	sort.Strings(sortedNames)

	ret := &RbPackage{
		Info:       info,
		Charts:     charts,
		KeyName:    keyName,
		Plain:      plainPkg,
		Raw:        raw,
		EntryNames: sortedNames,
	}
	if b, ok := entries["bgm"]; ok {
		ret.Bgm = b
	}
	if c, ok := entries["artwork"]; ok {
		ret.Cover = c
	}
	return ret, nil
}

// 防御：若将来需要 io.Reader 形式的入口可复用。
var _ = io.EOF
