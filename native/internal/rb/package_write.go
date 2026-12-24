package rb

import (
	"strconv"
	"strings"
)

// RawEntries 是原包条目集合。
type RawEntries = OrderedBytes

// ENTRY_NAMES 是导出包时保留的条目名（与官方包一致）。
var ENTRY_NAMES = []string{
	"info",
	"note_bas",
	"note_med",
	"note_har",
	"bgm",
	"pre",
	"artwork",
	"artwork2x",
	"title_b",
	"title_b2x",
	"title_w",
	"title_w2x",
	"artist_b",
	"artist_b2x",
	"artist_w",
	"artist_w2x",
}

func xmlEsc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func infoStr(k string, v *string) string {
	return "\t<key>" + k + "</key>\n\t<string>" + xmlEsc(Str(v)) + "</string>\n"
}

func infoInt(k string, v *float64) string {
	iv := 0.0
	if v != nil {
		iv = jsRound(*v)
	}
	return "\t<key>" + k + "</key>\n\t<integer>" + strconv.FormatFloat(iv, 'f', 0, 64) + "</integer>\n"
}

// BuildInfoXml 生成 info plist（和官方包同样的 13 个键，UTF-8 BOM 开头）。
func BuildInfoXml(info Info) []byte {
	basic, medium, hard := 0.0, 0.0, 0.0
	if info.Levels != nil {
		basic = info.Levels.Basic
		medium = info.Levels.Medium
		hard = info.Levels.Hard
	}
	body := infoStr("ArtistName", info.Artist) +
		infoStr("ArtistNameHira", info.ArtistHira) +
		infoStr("ArtistNameRoman", info.ArtistRoman) +
		infoInt("Basic", &basic) +
		infoInt("BpmMax", info.BpmMax) +
		infoInt("BpmMin", info.BpmMin) +
		infoInt("Hard", &hard) +
		infoInt("ID", info.ID) +
		infoInt("Medium", &medium) +
		infoStr("MusicName", info.Title) +
		infoStr("MusicNameHira", info.TitleHira) +
		infoStr("MusicNameRoman", info.TitleRoman) +
		infoInt("Version", floatPtr(2))
	if info.Levels != nil && info.Levels.Special > 0 {
		special := info.Levels.Special
		body += infoInt("Special", &special)
	}
	if se := info.SpecialEntry; se == "note_bas2" || se == "note_har2" || se == "note_med2" {
		body += "\t<key>Options</key>\n\t<dict>\n\t\t<key>" + se + "</key>\n\t\t<integer>1</integer>\n\t</dict>\n"
	}

	xmlStr := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n\n" +
		"<plist version=\"1.0\">\n<dict>\n" +
		body +
		"</dict>\n</plist>\n"

	out := make([]byte, 3+len(xmlStr))
	out[0] = 0xef
	out[1] = 0xbb
	out[2] = 0xbf
	copy(out[3:], xmlStr)
	return out
}

func floatPtr(v float64) *float64 { return &v }