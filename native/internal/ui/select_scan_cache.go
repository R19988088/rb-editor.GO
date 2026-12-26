package ui

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// v3.82 选曲扫描缓存。
//
// 曲库变大后每次进入选曲都全量解密/解析所有 .rb（2700+ 个包）会明显卡顿。
// 这里把每个文件的解析结果按 (path, size, mtime) 存到磁盘，下一次扫描时
// WalkDir 仍然枚举文件（很快），但只有新增或发生变化的文件才会被真正读取和解析；
// 未变化的文件直接复用缓存。封面单独存成小文件，避免把几千万字节塞进一个 JSON。
const selectScanCacheVersion = 1

type selectScanCacheEntry struct {
	Size     int64      `json:"size"`
	ModTime  int64      `json:"mtime"`
	Kind     string     `json:"kind"` // rb / rbproj / plybare / plypart
	Failed   bool       `json:"failed,omitempty"`
	Title    string     `json:"title,omitempty"`
	Artist   string     `json:"artist,omitempty"`
	Bpm      int        `json:"bpm,omitempty"`
	Levels   [4]float64 `json:"levels,omitempty"`
	Has      [4]bool    `json:"has,omitempty"`
	Known    [4]bool    `json:"known,omitempty"`
	Genre    int        `json:"genre,omitempty"`
	Cover    string     `json:"cover,omitempty"` // 封面缓存文件名（<sha1>.png）
}

type selectScanCacheFile struct {
	Version int                              `json:"version"`
	Entries map[string]selectScanCacheEntry `json:"entries"`
}

var (
	selectScanCacheMu sync.Mutex
	// 测试用：覆盖缓存文件路径；为 nil 时按用户缓存目录/环境变量。
	selectScanCachePathOverride func() string
	// 测试用：真正读取并解析一个文件前调用。
	selectScanParseHook func(path string)
)

func selectScanCachePath() string {
	if selectScanCachePathOverride != nil {
		return selectScanCachePathOverride()
	}
	if p := os.Getenv("RBEDITOR_SCAN_CACHE"); p != "" {
		return p
	}
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "RBEditor", "select_scan_cache.json")
}

func selectScanCoverDir(cachePath string) string {
	return cachePath + ".covers"
}

func loadSelectScanCache(cachePath string) map[string]selectScanCacheEntry {
	selectScanCacheMu.Lock()
	defer selectScanCacheMu.Unlock()
	return loadSelectScanCacheLocked(cachePath)
}

func loadSelectScanCacheLocked(cachePath string) map[string]selectScanCacheEntry {
	out := map[string]selectScanCacheEntry{}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return out
	}
	var cf selectScanCacheFile
	if err := json.Unmarshal(data, &cf); err != nil || cf.Version != selectScanCacheVersion || cf.Entries == nil {
		return out
	}
	for k, v := range cf.Entries {
		out[k] = v
	}
	return out
}

// saveSelectScanCacheMerged 把本次扫描更新的条目合并进磁盘缓存（重新读取一次再合并，
// 避免两个目录的扫描先后写盘时后写者覆盖前者的结果），然后原子替换。
func saveSelectScanCacheMerged(cachePath string, updates map[string]selectScanCacheEntry) {
	if len(updates) == 0 {
		return
	}
	selectScanCacheMu.Lock()
	defer selectScanCacheMu.Unlock()
	entries := loadSelectScanCacheLocked(cachePath)
	changed := false
	for k, v := range updates {
		if old, ok := entries[k]; !ok || old != v {
			entries[k] = v
			changed = true
		}
	}
	if !changed {
		return
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return
	}
	raw, err := json.Marshal(selectScanCacheFile{Version: selectScanCacheVersion, Entries: entries})
	if err != nil {
		return
	}
	tmp := cachePath + fmt.Sprintf(".tmp.%d", os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, cachePath)
}

// selectScanCoverName 计算某文件当前版本对应的封面缓存名。
func selectScanCoverName(path string, size, mtime int64) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", path, size, mtime)))
	return hex.EncodeToString(sum[:]) + ".png"
}

func writeSelectScanCover(cachePath, name string, data []byte) {
	if name == "" || len(data) == 0 {
		return
	}
	dir := selectScanCoverDir(cachePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

func readSelectScanCover(cachePath, name string) ([]byte, bool) {
	if name == "" {
		return nil, true
	}
	data, err := os.ReadFile(filepath.Join(selectScanCoverDir(cachePath), name))
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}