package ui

import (
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV335ShotSets 校验 v3.35 从 ReflecBeatNext v1.2.3 APK rbplus_shots.rbskin 解出的
// 33 套官方打击音（132 个 m4a）全部内嵌且为合法 m4a（第 4–8 字节 "ftyp"）。
func TestDemoV335ShotSets(t *testing.T) {
	if len(demoShotSetNames) != 33 {
		t.Fatalf("打击音套数应为 33，实际 %d", len(demoShotSetNames))
	}
	judges := []string{"just", "great", "good", "rival"}
	seen := map[string]bool{}
	for _, set := range demoShotSetNames {
		if seen[set] {
			t.Fatalf("打击音套名重复：%s", set)
		}
		seen[set] = true
		for ji, j := range judges {
			p := demoShotAsset(set, ji)
			if want := "se/shots/" + lowerASCII(set) + "_" + j + ".m4a"; p != want {
				t.Fatalf("demoShotAsset(%s,%d)=%q want %q", set, ji, p, want)
			}
			data, err := assets.Read(p)
			if err != nil || len(data) < 16 {
				t.Fatalf("缺少内嵌打击音 %s：%v", p, err)
			}
			if string(data[4:8]) != "ftyp" {
				t.Fatalf("%s 不是 m4a（头=%q）", p, data[:8])
			}
		}
	}
	// 未知套名回退 DEFAULT1；大小写不敏感。
	if got := demoShotAsset("nosuchset", 0); got != "se/shots/default1_just.m4a" {
		t.Fatalf("未知套应回退 DEFAULT1，实际 %q", got)
	}
	if got := demoShotAsset("bomb", 3); got != "se/shots/bomb_rival.m4a" {
		t.Fatalf("小写套名映射错误：%q", got)
	}
	if got := demoShotAsset("default1", 99); got != "se/shots/default1_just.m4a" {
		t.Fatalf("越界 judge 应回退 just：%q", got)
	}
	// APK 的 DEFAULT1 JUST 与既有 se/shot_just.m4a 字节一致（同一 SD_SHOT_DEFAULT1）。
	a, _ := assets.Read("se/shot_just.m4a")
	b, _ := assets.Read("se/shots/default1_just.m4a")
	if len(a) == 0 || string(a) != string(b) {
		t.Fatal("APK default1_just 应与既有 se/shot_just.m4a 字节一致")
	}
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
