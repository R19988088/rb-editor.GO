package rb

import "bytes"

// .rb 包里的条目有三种常见形态：
//  1. 官方加密（K1 / K2）：[密文][u32 明文长度][u32 密文长度]，解密后是明文；
//  2. 明文：社区/自制工具打包时直接写入 PNG / RBFF / plist / M4A，没有加密层；
//  3. RBHOT 私有容器：以 "=RBHOT=" 开头、后接 base64 文本，加密算法未公开。
//
// 本文件负责识别后两种形态，让读取不再只认官方 key。

// LooksLikePlainEntry 用 magic 判断条目是否已经是明文。
func LooksLikePlainEntry(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	if isRbff(b) {
		return true
	}
	if bytes.HasPrefix(b, []byte("<?xml")) || bytes.HasPrefix(b, []byte("\xef\xbb\xbf<?xml")) {
		return true
	}
	if string(b[4:8]) == "ftyp" { // M4A / MP4
		return true
	}
	if b[0] == 0x89 && string(b[1:4]) == "PNG" {
		return true
	}
	if bytes.HasPrefix(b, []byte("ID3")) { // MP3
		return true
	}
	if b[0] == 'O' && b[1] == 'g' && b[2] == 'g' && b[3] == 'S' { // OGG
		return true
	}
	if bytes.HasPrefix(b, []byte("PK\x03\x04")) { // 内嵌 zip
		return true
	}
	return false
}

// IsRbhotContainer 判断是否为 RBHOT 私有加密容器（"=RBHOT=" 头 + base64）。
func IsRbhotContainer(b []byte) bool {
	return bytes.HasPrefix(b, []byte("=RBHOT="))
}

// 识别包内条目的编码方式。
// keyName 为 "K1"/"K2" 表示官方加密；plain 为 true 表示条目是明文；
// 两者都不成立且命中 "=RBHOT=" 头时，rbbot 为 true。
func detectEncryption(raw *OrderedBytes) (keyName string, key []byte, plain, rbbot bool) {
	// 1) 官方加密：任一难度谱面能解出 RBFF 即认定
	for _, ce := range chartEntries {
		blob, ok := raw.Get(ce.entry)
		if !ok {
			continue
		}
		for _, cand := range KEYS {
			if p, err := DecryptEntry(blob, cand.Key); err == nil && isRbff(p) {
				return cand.Name, cand.Key, false, false
			}
		}
	}
	// 2) 明文包
	for _, name := range plainProbeEntries {
		if blob, ok := raw.Get(name); ok && LooksLikePlainEntry(blob) {
			return "", nil, true, false
		}
	}
	// 3) RBHOT 私有容器
	for _, name := range plainProbeEntries {
		if blob, ok := raw.Get(name); ok && IsRbhotContainer(blob) {
			return "", nil, false, true
		}
	}
	return "", nil, false, false
}

// plainProbeEntries 是判断编码方式时优先查看的条目。
var plainProbeEntries = []string{"note_bas", "note_med", "note_har", "info", "bgm", "artwork"}

// decodeEntry 解出单个条目的明文：按包的编码方式解密，或原样返回。
func decodeEntry(blob []byte, key []byte, plain bool) ([]byte, bool) {
	if plain {
		return blob, true
	}
	if len(key) == 0 {
		return nil, false
	}
	if p, err := DecryptEntry(blob, key); err == nil {
		return p, true
	}
	// 混合包兜底：个别条目没加密
	if LooksLikePlainEntry(blob) {
		return blob, true
	}
	return nil, false
}

// encodeEntry 按包的编码方式写回条目：无 key（明文包）时原样写入。
func encodeEntry(data, key []byte) []byte {
	if len(key) == 0 {
		return append([]byte{}, data...)
	}
	return EncryptEntry(data, key)
}
