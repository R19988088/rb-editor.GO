package ui

import (
	"bytes"
	"image/png"
	"testing"

	"rbeditor/internal/assets"
)

// v3.61：悠久演奏框体头像窗（86 张官方 characard 素材 / 随机选取 / 官方几何裁剪）。

func TestDemoV361AvatarAssets(t *testing.T) {
	n := 0
	for _, name := range assets.Names() {
		if len(name) < 6 || name[:6] != "chara/" || name[len(name)-4:] != ".png" {
			continue
		}
		b, err := assets.Read(name)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != 162 || cfg.Height != 232 {
			t.Fatalf("%s 应为 162×232 PNG，实际 %dx%d err=%v", name, cfg.Width, cfg.Height, err)
		}
		n++
	}
	if n != demoRFAvatarCount {
		t.Fatalf("chara/ 内嵌角色卡应为 %d 张，实际 %d", demoRFAvatarCount, n)
	}
	if demoAvatarCardAsset(0) != "chara/characard_s_000" ||
		demoAvatarCardAsset(85) != "chara/characard_s_085" {
		t.Fatalf("头像素材键命名不符: %q / %q", demoAvatarCardAsset(0), demoAvatarCardAsset(85))
	}
	if demoAvatarCardNorm(86) != 0 || demoAvatarCardNorm(-1) != 85 || demoAvatarCardNorm(85) != 85 {
		t.Fatalf("头像索引规整错误")
	}
}

func TestDemoV361AvatarPickPair(t *testing.T) {
	// 确定性随机源：YOU=5、RIVAL 在 0..84 取 5 → 自动 +1 成 6（避免两位同卡）。
	seq := []int{5, 5}
	i := 0
	you, rival := demoAvatarPickPair(func(n int) int {
		if n != demoRFAvatarCount && n != demoRFAvatarCount-1 {
			t.Fatalf("intn 参数=%d 不符合头像范围", n)
		}
		v := seq[i]
		i++
		if v >= n {
			v = n - 1
		}
		return v
	})
	if you != 5 || rival != 6 || you == rival {
		t.Fatalf("抽卡结果 you=%d rival=%d want 5/6", you, rival)
	}
	// 另一侧边界：YOU=85，RIVAL 取 84 → 保持 84。
	seq = []int{85, 84}
	i = 0
	you, rival = demoAvatarPickPair(func(n int) int {
		v := seq[i]
		i++
		return v
	})
	if you != 85 || rival != 84 || you == rival {
		t.Fatalf("边界抽卡结果 you=%d rival=%d want 85/84", you, rival)
	}
	// 运行时入口：每次调用都落在合法范围且两卡不同。
	a := newFixTestApp(t)
	for k := 0; k < 30; k++ {
		a.pickDemoAvatars()
		if a.demoAvatarYou < 0 || a.demoAvatarYou >= demoRFAvatarCount ||
			a.demoAvatarRival < 0 || a.demoAvatarRival >= demoRFAvatarCount ||
			a.demoAvatarYou == a.demoAvatarRival {
			t.Fatalf("第 %d 次抽卡非法: you=%d rival=%d", k, a.demoAvatarYou, a.demoAvatarRival)
		}
	}
}

func TestDemoV361AvatarRects(t *testing.T) {
	clip, card := demoRFAvatarRects(0, 0, 1, demoRFAvatarYouCX)
	// 左窗：(32,1128+119)=(32,1247) → 140×90；卡：162×232 中心 (102,1128+164=1292)。
	if clip.L != 32 || clip.T != 1247 || clip.R != 172 || clip.B != 1337 {
		t.Fatalf("左头像窗矩形=%+v want (32,1247)-(172,1337)", clip)
	}
	if card.L != 21 || card.T != 1176 || card.R != 183 || card.B != 1408 {
		t.Fatalf("左角色卡矩形=%+v want (21,1176)-(183,1408)", card)
	}
	clip, card = demoRFAvatarRects(0, 0, 1, demoRFAvatarRivalCX)
	if clip.L != 626 || clip.T != 1247 || clip.R != 766 || clip.B != 1337 {
		t.Fatalf("右头像窗矩形=%+v want (626,1247)-(766,1337)", clip)
	}
	if card.L != 615 || card.T != 1176 || card.R != 777 || card.B != 1408 {
		t.Fatalf("右角色卡矩形=%+v want (615,1176)-(777,1408)", card)
	}
	// 缩放/平移：unit=0.9、ox=100、oy=50 时窗口中心应落在 (100+102*0.9, 50+1292*0.9)。
	clip, _ = demoRFAvatarRects(100, 50, 0.9, demoRFAvatarYouCX)
	cx, cy := (clip.L+clip.R)/2, (clip.T+clip.B)/2
	wantCX, wantCY := float32(100+102*0.9), float32(50+1292*0.9)
	if cx < wantCX-0.01 || cx > wantCX+0.01 || cy < wantCY-0.01 || cy > wantCY+0.01 {
		t.Fatalf("缩放后窗口中心=(%v,%v) want (%v,%v)", cx, cy, wantCX, wantCY)
	}
}

func TestDemoV361AvatarDrawSmoke(t *testing.T) {
	a := newFixTestApp(t)
	a.demo = &demoState{active: true, skin: demoSkinReflesia}
	a.demoAvatarYou, a.demoAvatarRival = 2, 11
	c := newCanvas(a, a.r)
	for _, n := range []string{demoAvatarCardAsset(2), demoAvatarCardAsset(11)} {
		if !c.r.HasImage(n) {
			t.Fatalf("渲染器缺头像素材 %s", n)
		}
	}
	// 直接调用不 panic；框体存在时 drawDemoRfFrame6 也走通（含头像裁剪 + 框体覆盖）。
	a.drawDemoRfAvatars6(c, 0, 0, 1)
	L := demoLayoutAtMode(c, false, true)
	a.drawDemoRfFrame6(c, L)
}
