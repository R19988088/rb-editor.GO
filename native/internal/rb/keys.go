package rb

import "encoding/hex"

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// K1 = MD5("Konami ReflecBeat For iOS.")
var K1 = mustHex("8f26f67751ad5494153a6c98fa85fe1f")

// K2 = MD5("Konami ReflecBeatplus.")
var K2 = mustHex("404bd8026bec6466e532dbf02d0de5e4")

// KeyEntry 是一把候选 key。
type KeyEntry struct {
	Name string
	Key  []byte
}

// KEYS 与上游顺序一致：K1 先、K2 后。
var KEYS = []KeyEntry{
	{Name: "K1", Key: K1},
	{Name: "K2", Key: K2},
}