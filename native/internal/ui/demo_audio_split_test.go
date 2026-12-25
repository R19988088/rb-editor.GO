package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"rbeditor/internal/assets"
)

// TestR6BGMAllFourEmbedded 校验 v3.71：6 代原版 4 首 BGM（RB_悠久/assets/audio/bgm）全部原样入库，
// 其中 select/ready 两首分别对应选曲与 GMVS 准备画面（loadAll 预解码的 buf 键也在）。
func TestR6BGMAllFourEmbedded(t *testing.T) {
	want := map[string]struct {
		size int
		sha  string
	}{
		"r6/bgm/sys_bgm_music_select.ogg": {946238, "c2ce6d259d882a5b6a59ff1e02cfa6a3e63eaffaf7ce169d5b9873d55090dfb4"},
		"r6/bgm/sys_bgm_ready.ogg":        {202694, "411760a375781170976e19f098302f2873708a40a9b1d26bf1222038839219ff"},
		"r6/bgm/sys_bgm_opening.ogg":      {550098, "23d3c7c79a2d5d9e3028384d465f81727a6570b2b67e726653e1c6035eb3bfd3"},
		"r6/bgm/sys_bgm_mode_select.ogg":  {704598, "9ef275153f48c84e3a9d85a8b907e1594f00872862200fea1d1a80641f926a38"},
	}
	for path, w := range want {
		data, err := assets.Read(path)
		if err != nil {
			t.Fatalf("缺少内嵌 BGM %s：%v", path, err)
		}
		if len(data) != w.size {
			t.Fatalf("%s 大小=%d，期望 %d", path, len(data), w.size)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != w.sha {
			t.Fatalf("%s SHA-256=%s，期望 %s", path, got, w.sha)
		}
		if len(data) < 4 || string(data[:4]) != "OggS" {
			t.Fatalf("%s 不是合法 OGG 文件", path)
		}
	}
	if r6BGMBufSelect != "r6:bgm:select" || r6BGMAsset != "r6/bgm/sys_bgm_music_select.ogg" {
		t.Fatalf("选曲 BGM 常量不匹配: buf=%q asset=%q", r6BGMBufSelect, r6BGMAsset)
	}
	if r6BGMBufReady != "r6:bgm:ready" || r6BGMReadyAsset != "r6/bgm/sys_bgm_ready.ogg" {
		t.Fatalf("GMVS BGM 常量不匹配: buf=%q asset=%q", r6BGMBufReady, r6BGMReadyAsset)
	}
	bgmCount := 0
	for _, name := range assets.Names() {
		if strings.HasPrefix(name, "r6/bgm/") {
			bgmCount++
		}
	}
	if bgmCount != 4 {
		t.Fatalf("r6/bgm 应恰好 4 首原版 BGM，实际 %d", bgmCount)
	}
	// 36 个悠久原版 SE 必须全部在库且为合法 OGG（与 r6SENames 加载表一致）。
	if len(r6SENames) != 36 {
		t.Fatalf("r6SENames 应为 36 个，实际 %d", len(r6SENames))
	}
	for _, name := range r6SENames {
		data, err := assets.Read("r6/se/" + name + ".ogg")
		if err != nil {
			t.Fatalf("缺少内嵌悠久 SE %s：%v", name, err)
		}
		if len(data) < 4 || string(data[:4]) != "OggS" {
			t.Fatalf("悠久 SE %s 不是合法 OGG", name)
		}
	}
}

// TestDemoAudioSkinSplit 校验界面音按皮肤彻底分流：
// 悠久（6 代）→ r6/se 原版 OGG；经典（5 代）→ 既有 m4a；d==nil 回落经典。
func TestDemoAudioSkinSplit(t *testing.T) {
	rf := &demoState{skin: demoSkinReflesia}
	cl := &demoState{skin: demoSkinClassic}
	cases := []struct {
		classic, r6 string
	}{
		{"se_window_open", "sys_window_open"},
		{"se_window_close", "sys_window_close"},
		{"se_tab", "sys_tab_change"},
	}
	for _, c := range cases {
		if got, want := demoSkinSEKey(rf, c.classic, c.r6), "r6:"+c.r6; got != want {
			t.Fatalf("悠久 key(%s,%s)=%q，期望 %q", c.classic, c.r6, got, want)
		}
		if got := demoSkinSEKey(cl, c.classic, c.r6); got != c.classic {
			t.Fatalf("经典 key(%s,%s)=%q，期望 %q", c.classic, c.r6, got, c.classic)
		}
		if got := demoSkinSEKey(nil, c.classic, c.r6); got != c.classic {
			t.Fatalf("nil 皮肤应回落经典 %q，实际 %q", c.classic, got)
		}
	}
}

// TestSelectVSReadyBGM 校验打开 GMVS 切到 6 代原版 sys_bgm_ready，关闭时恢复选曲 BGM。
func TestSelectVSReadyBGM(t *testing.T) {
	a := &App{}
	a.selectUI = &selectState{
		active: true,
		songs:  []selectSong{{Path: `demo.rb`, Kind: "rb", Title: "Demo", Has: [4]bool{true, true, true, false}, Levels: [4]float64{2, 5, 8, 0}, curDiff: 2}},
		order:  []int{0},
		sel:    0,
	}
	a.demoSE = &demoSEBank{
		ready: true,
		bufs: map[string][]float32{
			r6BGMBufSelect: {0.1},
			r6BGMBufReady:  {0.1},
		},
	}
	a.selectOpenVS()
	if a.demoSE.loopKey != r6BGMBufReady {
		t.Fatalf("打开 GMVS 后循环 BGM=%q，期望 %q", a.demoSE.loopKey, r6BGMBufReady)
	}
	a.selectCloseVS()
	if a.demoSE.loopKey != r6BGMBufSelect {
		t.Fatalf("关闭 GMVS 后循环 BGM=%q，期望 %q", a.demoSE.loopKey, r6BGMBufSelect)
	}
}
