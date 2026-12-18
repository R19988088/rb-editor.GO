// 有限尝试：猜测 RBHOT “=RBHOT=” 容器的加密方式（一次性调查脚本，不属于产品代码）。
// 用法：go run ./parity/crack <file.rb> [entry]
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"rbeditor/internal/rb"
)

func printableRatio(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	n := 0
	for _, c := range b {
		if (c >= 32 && c < 127) || c == 9 || c == 10 || c == 13 {
			n++
		}
	}
	return float64(n) / float64(len(b))
}

func looksPlain(b []byte) bool {
	if bytes.HasPrefix(b, []byte("<?xml")) || bytes.HasPrefix(b, []byte("\xef\xbb\xbf<?xml")) {
		return true
	}
	if len(b) > 4 && string(b[:4]) == "RBFF" {
		return true
	}
	if bytes.HasPrefix(b, []byte("\x89PNG")) || (len(b) > 8 && string(b[4:8]) == "ftyp") {
		return true
	}
	// 文本型明文要求很高占比，避免把随机字节误判
	return printableRatio(b) > 0.97
}

func try(name string, out []byte) bool {
	if looksPlain(out) {
		fmt.Printf("  ★ 命中 %s: head=%q ratio=%.2f\n", name, string(out[:min(40, len(out))]), printableRatio(out))
		return true
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	entry := "info"
	if len(os.Args) > 2 {
		entry = os.Args[2]
	}
	raw, err := rb.Unzip(data)
	if err != nil {
		panic(err)
	}
	blob, _ := raw.Get(entry)
	payload := blob[12:]
	ct, err := base64.StdEncoding.DecodeString(string(payload))
	if err != nil {
		panic(err)
	}
	fmt.Printf("entry=%s ciphertext=%d bytes\n", entry, len(ct))

	keyCands := []string{"RBHOT", "rbhot", "=RBHOT=", "RBHOTRB", "rbhot-rb", "RBHOT2020", "rbeditor", "Konami ReflecBeat For iOS.", "Konami ReflecBeatplus."}
	type k struct {
		name string
		data []byte
	}
	var keys []k
	for _, s := range keyCands {
		h := md5.Sum([]byte(s))
		keys = append(keys, k{s + "/md5", h[:]})
		h2 := sha256.Sum256([]byte(s))
		keys = append(keys, k{s + "/sha256[:16]", h2[:16]}, k{s + "/sha256", h2[:]})
		keys = append(keys, k{s + "/raw", []byte(s)})
	}
	ivs := []struct {
		name string
		data []byte
	}{
		{"ct[:16]", ct[:16]},
		{"zeros", make([]byte, 16)},
		{"RBHOT-iv", []byte("RBHOT-iv-0000000")},
	}

	hit := false
	// RC4
	for _, kk := range keys {
		c, err := rc4.NewCipher(kk.data)
		if err != nil {
			continue
		}
		out := make([]byte, len(ct))
		c.XORKeyStream(out, ct)
		if try("RC4("+kk.name+")", out) {
			hit = true
		}
	}
	// AES-CTR / CFB / OFB
	for _, kk := range keys {
		for _, bl := range []int{16, 24, 32} {
			if len(kk.data) < bl {
				continue
			}
			block, err := aes.NewCipher(kk.data[:bl])
			if err != nil {
				continue
			}
			for _, iv := range ivs {
				ivb := make([]byte, 16)
				copy(ivb, iv.data)
				out := make([]byte, len(ct))
				cipher.NewCTR(block, ivb).XORKeyStream(out, ct)
				if try(fmt.Sprintf("AES-%d-CTR(%s,%s)", bl*8, kk.name, iv.name), out) {
					hit = true
				}
				out2 := make([]byte, len(ct))
				cipher.NewCFBDecrypter(block, ivb).XORKeyStream(out2, ct)
				if try(fmt.Sprintf("AES-%d-CFB(%s,%s)", bl*8, kk.name, iv.name), out2) {
					hit = true
				}
				out3 := make([]byte, len(ct))
				cipher.NewOFB(block, ivb).XORKeyStream(out3, ct)
				if try(fmt.Sprintf("AES-%d-OFB(%s,%s)", bl*8, kk.name, iv.name), out3) {
					hit = true
				}
			}
		}
	}
	// Blowfish 变体（官方 .rb 用的那套）当流密码用
	for _, kk := range rb.KEYS {
		bf := rb.NewBlowfishVariant(kk.Key)
		out := make([]byte, len(ct))
		var ctr uint64
		for i := 0; i < len(ct); i += 8 {
			var hi, lo uint32
			hi = uint32(ctr >> 32)
			lo = uint32(ctr)
			var ksHi, ksLo uint32
			ksHi, ksLo = bf.EncryptBlock(hi, lo)
			_ = ksHi
			_ = ksLo
			// 把两块 keystream 写出去（hi 与 lo 各 4 字节）
			for j := 0; j < 4 && i+j < len(ct); j++ {
				out[i+j] = ct[i+j] ^ byte(ksHi>>(24-8*j))
			}
			for j := 0; j < 4 && i+4+j < len(ct); j++ {
				out[i+4+j] = ct[i+4+j] ^ byte(ksLo>>(24-8*j))
			}
			ctr++
		}
		if try("BlowfishVariant-CTR("+kk.Name+")", out) {
			hit = true
		}
	}
	if !hit {
		fmt.Println("  未命中任何常见方案；该容器的密钥/算法应为私有实现。")
	}
	fmt.Println("header:", strings.ToUpper(fmt.Sprintf("%x", blob[:12])))
}
