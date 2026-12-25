package ui

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"rbeditor/internal/render"
)

// v3.65：悠久（6 代）演奏框体底部玩家/对手信息（店铺名 + 玩家名 + 头像）。
//
// 默认每次进入演示 / 重新开始时随机；也可在根目录放 player.txt（UTF-8）固定：
//
//	you_name=悠久旅人          # 左侧玩家名（也接受 name / 玩家名）
//	rival_name=月下星屑        # 右侧对手名（也接受 rival / 对手名）
//	you_shop=東京・秋葉原      # 左侧店铺名（也接受 shop / 玩家店铺）
//	rival_shop=大阪・梅田      # 右侧店铺名（也接受 对手店铺）
//	you_avatar=3               # 0..85 或 random（也接受 玩家头像）
//	rival_avatar=random        # 0..85 或 random（也接受 对手头像）
//
// 配置文件搜索顺序：环境变量 RB_PLAYER_TXT 指定的文件 → exe 所在目录及上级
// （最多 3 层，兼容 native\build\RBEditor.exe → 工程根）→ 当前工作目录及上级（4 层）；
// 每层依次找 player.txt / rb_player.txt / 玩家信息.txt。未配置的字段保持随机。

type demoProfileInfo struct {
	YouName, RivalName     string
	YouShop, RivalShop     string
	YouAvatar, RivalAvatar int // -1 = 随机
}

var demoRFYouNames = []string{
	"悠久旅人", "星屑のリフレクター", "カラフルニック", "コレット", "月下星屑",
	"黄昏の奏者", "リフレクター零", "つきかげ", "ハルカゼ", "悠久の旅人",
}

var demoRFRivalNames = []string{
	"月下星屑", "夜想曲", "リバーサル", "星屑のリフレクター", "カラフルニック",
	"悠久旅人", "コレット", "ライバル君", "疾風", "つきかげ",
}

var demoRFYouShops = []string{
	"東京・秋葉原", "大阪・梅田", "京都・河原町", "福岡・天神", "名古屋・栄",
	"台北・西門", "成都・春熙路", "北京・三里屯", "横浜・みなとみらい",
}

var demoRFRivalShops = []string{
	"大阪・梅田", "東京・池袋", "京都・四条", "札幌・大通", "神戸・三宮",
	"台北・信義", "上海・南京路", "広島・紙屋町",
}

// demoProfileConfigPaths 返回候选配置文件路径（去重、保序）。
func demoProfileConfigPaths() []string {
	if p := strings.TrimSpace(os.Getenv("RB_PLAYER_TXT")); p != "" {
		return []string{p}
	}
	names := []string{"player.txt", "rb_player.txt", "玩家信息.txt"}
	seen := map[string]bool{}
	var out []string
	addDirChain := func(dir string, levels int) {
		for i := 0; i <= levels && dir != ""; i++ {
			for _, n := range names {
				p := filepath.Join(dir, n)
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		addDirChain(filepath.Dir(exe), 3)
	}
	if wd, err := os.Getwd(); err == nil {
		addDirChain(wd, 4)
	}
	return out
}

// loadDemoProfileConfig 读取找到的第一个配置文件；没有则返回全空（全部随机）。
func loadDemoProfileConfig() demoProfileInfo {
	p := demoProfileInfo{YouAvatar: -1, RivalAvatar: -1}
	for _, path := range demoProfileConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		parsed := parseDemoProfileConfig(string(data))
		if parsed.YouAvatar < 0 && parsed.RivalAvatar < 0 {
			parsed.YouAvatar, parsed.RivalAvatar = -1, -1
		}
		return parsed
	}
	return p
}

func demoProfileNormKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	repl := strings.NewReplacer(" ", "", "\t", "", "_", "", "-", "", "　", "")
	return repl.Replace(s)
}

func demoProfileParseAvatar(v string) int {
	v = strings.ToLower(strings.TrimSpace(strings.Trim(v, `"'“”`)))
	if v == "" || v == "random" || v == "rand" || v == "随机" || v == "any" {
		return -1
	}
	// 取最后一段数字（支持 "3"、"008"、"characard_s_008.png"）。
	best := ""
	cur := ""
	for _, r := range v {
		if r >= '0' && r <= '9' {
			cur += string(r)
		} else {
			if cur != "" {
				best = cur
			}
			cur = ""
		}
	}
	if cur != "" {
		best = cur
	}
	if best == "" {
		return -1
	}
	n := 0
	for _, r := range best {
		n = n*10 + int(r-'0')
	}
	if n < 0 || n >= demoRFAvatarCount {
		return -1
	}
	return n
}

func parseDemoProfileConfig(text string) demoProfileInfo {
	p := demoProfileInfo{YouAvatar: -1, RivalAvatar: -1}
	text = strings.TrimPrefix(text, "\ufeff")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		line = strings.TrimPrefix(line, "\ufeff")
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		// 去掉行内注释（空白后的 #）。
		if i := strings.Index(line, " #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		sepIdx, sepLen := -1, 0
		for i, r := range line {
			if r == '=' || r == ':' || r == '：' || r == '＝' {
				sepIdx = i
				sepLen = len(string(r))
				break
			}
		}
		if sepIdx < 0 {
			continue
		}
		key := demoProfileNormKey(line[:sepIdx])
		val := strings.TrimSpace(line[sepIdx+sepLen:])
		val = strings.TrimSpace(strings.Trim(val, `"'“”`))
		switch key {
		case "youname", "playername", "name", "玩家名", "自己名", "自己的名字", "你的名字", "我方名":
			if val != "" && !strings.EqualFold(val, "random") && val != "随机" {
				p.YouName = val
			}
		case "rivalname", "opponentname", "rival", "对手名", "对方名", "对手的名字", "对方的名字":
			if val != "" && !strings.EqualFold(val, "random") && val != "随机" {
				p.RivalName = val
			}
		case "youshop", "playershop", "shop", "玩家店铺", "自己店铺", "自己的店铺", "我方店铺", "店铺名":
			if val != "" && !strings.EqualFold(val, "random") && val != "随机" {
				p.YouShop = val
			}
		case "rivalshop", "opponentshop", "对手店铺", "对方店铺", "对手的店铺", "对方的店铺":
			if val != "" && !strings.EqualFold(val, "random") && val != "随机" {
				p.RivalShop = val
			}
		case "youavatar", "playeravatar", "avatar", "玩家头像", "自己头像", "自己的头像", "我方头像", "头像":
			p.YouAvatar = demoProfileParseAvatar(val)
		case "rivalavatar", "opponentavatar", "对手头像", "对方头像", "对手的头像", "对方的头像":
			p.RivalAvatar = demoProfileParseAvatar(val)
		}
	}
	return p
}

func demoPickName(list []string, avoid string, intn func(int) int) string {
	if len(list) == 0 {
		return ""
	}
	if intn == nil {
		intn = rand.Intn
	}
	for k := 0; k < 4; k++ {
		s := list[intn(len(list))]
		if s != avoid {
			return s
		}
	}
	return list[0]
}

// applyDemoProfile 选出生效的玩家 / 对手资料（随机为底，player.txt 字段覆盖）并写入 App。
func (a *App) applyDemoProfile() demoProfileInfo {
	p := loadDemoProfileConfig()
	you, rival := demoAvatarPickPair(rand.Intn)
	switch {
	case p.YouAvatar >= 0 && p.RivalAvatar >= 0:
		you = demoAvatarCardNorm(p.YouAvatar)
		rival = demoAvatarCardNorm(p.RivalAvatar)
	case p.YouAvatar >= 0:
		you = demoAvatarCardNorm(p.YouAvatar)
		if rival == you {
			rival = (you + 1 + rand.Intn(demoRFAvatarCount-1)) % demoRFAvatarCount
		}
	case p.RivalAvatar >= 0:
		rival = demoAvatarCardNorm(p.RivalAvatar)
		if rival == you {
			you = (rival + 1 + rand.Intn(demoRFAvatarCount-1)) % demoRFAvatarCount
		}
	}
	youName := p.YouName
	if youName == "" {
		youName = demoPickName(demoRFYouNames, "", rand.Intn)
	}
	rivalName := p.RivalName
	if rivalName == "" {
		rivalName = demoPickName(demoRFRivalNames, youName, rand.Intn)
	}
	youShop := p.YouShop
	if youShop == "" {
		youShop = demoPickName(demoRFYouShops, "", rand.Intn)
	}
	rivalShop := p.RivalShop
	if rivalShop == "" {
		rivalShop = demoPickName(demoRFRivalShops, youShop, rand.Intn)
	}
	a.demoAvatarYou, a.demoAvatarRival = you, rival
	a.demoYouName, a.demoRivalName = youName, rivalName
	a.demoYouShop, a.demoRivalShop = youShop, rivalShop
	return demoProfileInfo{
		YouName: youName, RivalName: rivalName,
		YouShop: youShop, RivalShop: rivalShop,
		YouAvatar: you, RivalAvatar: rival,
	}
}

// drawDemoRfNames6 在悠久框体下方左右两块羊皮纸框内绘制两行信息：
// 上行=店铺名（SHOP），下行=玩家名（NAME）；位置按 gmframe00_frame_down.png 羊皮纸预留区对齐。
func (a *App) drawDemoRfNames6(c *canvas, ox, oy, unit float64) {
	if a == nil || c == nil || c.r == nil || c.demo == nil {
		return
	}
	col := render.Hex(0x3e2a14)
	drawFit := func(txt string, x, y, w, h, size float64) {
		txt = strings.TrimSpace(txt)
		if txt == "" {
			return
		}
		r := render.Rect{L: float32(ox + x*unit), T: float32(oy + y*unit), R: float32(ox + (x+w)*unit), B: float32(oy + (y+h)*unit)}
		st := c.textStyle(float32(size*unit), 700, col)
		st.Align = 1
		st.VAlign = 1
		if tw := c.measure(txt, st); tw > r.R-r.L-6 {
			if tw > 0 {
				ns := float32(size*unit) * (r.R - r.L - 6) / tw
				if ns < 8 {
					ns = 8
				}
				st = c.textStyle(ns, 700, col)
				st.Align = 1
				st.VAlign = 1
			}
		}
		c.r.PushClip(r)
		c.text(txt, r, st)
		c.r.PopClip()
	}
	// 相对 frame_down 顶部（demoRFFrameDownTop=1128）的羊皮纸内容区：
	// 左框（YOU）x≈178..344；行1 y≈134..170，行2 y≈174..202。
	// 右框（RIVAL）x≈466..626。
	const top = demoRFFrameDownTop
	drawFit(a.demoYouShop, 180, top+134, 162, 34, 13.5)
	drawFit(a.demoYouName, 180, top+174, 162, 28, 16.5)
	drawFit(a.demoRivalShop, 466, top+134, 160, 34, 13.5)
	drawFit(a.demoRivalName, 466, top+174, 160, 28, 16.5)
}
