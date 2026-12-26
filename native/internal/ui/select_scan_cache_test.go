package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestSelectScanCacheReusesUnchanged 验证扫描缓存：
// 第一次扫描解析所有文件，第二次（文件未变化）不再读取解析，修改某个文件后只重新解析该文件。
func TestSelectScanCacheReusesUnchanged(t *testing.T) {
	srcDir := `E:\000 app\RB_悠久\assets\charts`
	if st, err := os.Stat(srcDir); err != nil || !st.IsDir() {
		t.Skipf("样本目录不存在: %s", srcDir)
	}
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "charts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{"1k01_colorful_b.ply", "1k01_colorful_m.ply", "1k01_colorful_h.ply", "1k01_colorful_w.ply"}
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(srcDir, n))
		if err != nil {
			t.Skipf("样本文件不存在: %s", n)
		}
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cachePath := filepath.Join(tmp, "cache", "select_scan_cache.json")
	selectScanCachePathOverride = func() string { return cachePath }
	defer func() {
		selectScanCachePathOverride = nil
		selectScanParseHook = nil
	}()

	scan := func() []*selectSong {
		var songs []*selectSong
		scanSelectDir(dir, false, func() bool { return false },
			func(m selectScanMsg) {
				if m.kind == selectMsgSong && m.song != nil {
					songs = append(songs, m.song)
				}
			}, func(m selectScanMsg) {})
		return songs
	}

	parsed := map[string]int{}
	selectScanParseHook = func(path string) { parsed[filepath.Base(path)]++ }

	songs1 := scan()
	if len(songs1) != 1 || songs1[0].Kind != "ply" {
		t.Fatalf("第一次扫描结果异常: %+v", songs1)
	}
	var has [4]bool
	for i := range songs1[0].Has {
		has[i] = songs1[0].Has[i]
	}
	if has != [4]bool{true, true, true, true} {
		t.Fatalf("第一次扫描难度不全: %+v", has)
	}
	if len(parsed) != 4 {
		t.Fatalf("第一次扫描应解析 4 个文件，实际 %v", parsed)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("缓存文件未生成: %v", err)
	}

	// 第二次：文件均未变化，不应再读取解析任何文件。
	parsed = map[string]int{}
	songs2 := scan()
	if len(songs2) != 1 || songs2[0].Title != songs1[0].Title || songs2[0].Bpm != songs1[0].Bpm || songs2[0].Has != has {
		t.Fatalf("缓存复用结果不一致: %+v", songs2)
	}
	if len(parsed) != 0 {
		t.Fatalf("未变化文件不应重新解析，实际解析了 %v", parsed)
	}

	// 修改其中一个文件（大小与 mtime 变化）：只应重新解析这一个。
	changed := filepath.Join(dir, "1k01_colorful_h.ply")
	time.Sleep(10 * time.Millisecond)
	data, _ := os.ReadFile(changed)
	if err := os.WriteFile(changed, data, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(changed, now, now); err != nil {
		t.Fatal(err)
	}
	parsed = map[string]int{}
	songs3 := scan()
	if len(songs3) != 1 || songs3[0].Has != has {
		t.Fatalf("变更后扫描结果异常: %+v", songs3)
	}
	if len(parsed) != 1 || parsed["1k01_colorful_h.ply"] != 1 {
		t.Fatalf("只应重新解析被修改的文件，实际 %v", parsed)
	}
}

// TestSelectScanCacheFailedFile 验证坏文件也会缓存失败结果，避免每次扫描重复读取。
func TestSelectScanCacheFailedFile(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "lib")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.rb"), []byte("not a package"), 0o644); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(tmp, "cache.json")
	selectScanCachePathOverride = func() string { return cachePath }
	defer func() {
		selectScanCachePathOverride = nil
		selectScanParseHook = nil
	}()

	parsed := 0
	selectScanParseHook = func(path string) { parsed++ }
	scan := func() int {
		failed := -1
		scanSelectDir(dir, false, func() bool { return false },
			func(m selectScanMsg) {},
			func(m selectScanMsg) { failed = m.failed })
		return failed
	}
	if f := scan(); f != 1 || parsed != 1 {
		t.Fatalf("第一次扫描 failed=%d parsed=%d", f, parsed)
	}
	if f := scan(); f != 1 || parsed != 1 {
		t.Fatalf("第二次扫描应复用失败缓存，failed=%d parsed=%d", f, parsed)
	}
}