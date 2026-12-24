package rb

import (
	"os"
	"path/filepath"
	"testing"

	"rbeditor/internal/chart"
)

// TestParseRbffV20SwitchNegativeDelta 悠久 .ply 的 SwitchLong（type 4）SOP 表允许负 delta：
// 绝对检查点时间 = base + delta，只要晚于父音符命中时刻即合法（实机样本 1k18_broken_w.ply：
// hit=1622, base=2304, delta=-480/-277 → 1824/2027）。
func TestParseRbffV20SwitchNegativeDelta(t *testing.T) {
	notes := []v20NoteSpec{
		{start: -778, fly: 2400, color: 0, typ: 4, pos: 2}, // hit 1622 SwitchLong
	}
	cps := [][5]int32{
		{0, 0, -480, 2304, 0}, // 1824 route 0
		{0, 1, -277, 2304, 1}, // 2027 route 1
	}
	c, err := ParseRbff(buildV20Chart(t, notes, nil, cps))
	if err != nil {
		t.Fatalf("负 delta Switch SOP 应可解析: %v", err)
	}
	if len(c.SwitchCP) != 2 || c.SwitchCP[0].Time != 1824 || c.SwitchCP[0].Route != 0 ||
		c.SwitchCP[1].Time != 2027 || c.SwitchCP[1].Route != 1 {
		t.Fatalf("SwitchCP=%+v", c.SwitchCP)
	}
	ms := ChartToNotes(c, 1)
	if len(ms) != 1 || ms[0].Kind != chart.KindSwitch || len(ms[0].SwitchPath) != 2 ||
		ms[0].SwitchPath[0].Time != 1824 || ms[0].SwitchPath[1].Time != 2027 {
		t.Fatalf("Switch note=%+v", ms)
	}

	// 检查点仍早于父音符命中时刻的非法数据必须报错。
	bad := [][5]int32{{0, 0, -2000, 2304, 0}} // 304 < 1622
	if _, err := ParseRbff(buildV20Chart(t, notes, nil, bad)); err == nil {
		t.Fatal("SOP 时间早于父音符应报错")
	}
}

// TestParseReflesiaAssetsPly 扫描原版悠久素材目录（存在时）里的全部 .ply：v20 解析不应失败，
// 含 type 4（SwitchLong）的谱面必须解析出 SwitchPath 检查点。
func TestParseReflesiaAssetsPly(t *testing.T) {
	dir := `E:\000 app\RB_悠久\assets\charts`
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skip("原版悠久素材目录不存在")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.ply"))
	if len(files) == 0 {
		t.Skip("无 .ply 样本")
	}
	switchNotes, switchFiles := 0, 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读取 %s: %v", f, err)
		}
		c, err := ParseRbff(data)
		if err != nil {
			t.Fatalf("解析 %s（%d B）失败: %v", filepath.Base(f), len(data), err)
		}
		has := false
		for _, n := range c.Notes {
			if n.Type == 4 {
				switchNotes++
				has = true
				// 每个 Switch 父音符都必须有检查点
				found := false
				for _, cp := range c.SwitchCP {
					if int(cp.Parent) == n.Number {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("%s: SwitchLong 音符 %d 缺检查点", filepath.Base(f), n.Number)
				}
			}
		}
		if has {
			switchFiles++
		}
	}
	t.Logf("解析 %d 个 .ply 全部通过：%d 个文件含 SwitchLong，共 %d 颗", len(files), switchFiles, switchNotes)
	if switchFiles == 0 {
		t.Fatal("样本中预期存在含 type 4 的谱面")
	}
}
