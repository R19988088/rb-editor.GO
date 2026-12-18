package rb

import (
	"encoding/binary"
	"errors"
)

// rbplus 自定义 Blowfish 变体（移植自 rbplus-rb-format/csharp/RbDecrypt.cs）。
var blowfishIV = [8]byte{0xe3, 0x66, 0x31, 0xda, 0x2c, 0x85, 0xa0, 0x64}

// BlowfishVariant 是 rbplus 的 Blowfish 变体。
type BlowfishVariant struct {
	P [18]uint32
	S [4][256]uint32
}

func be32(d []byte, o int) uint32 {
	return uint32(d[o])<<24 | uint32(d[o+1])<<16 | uint32(d[o+2])<<8 | uint32(d[o+3])
}

// NewBlowfishVariant 用 key 初始化 P/S 表。
func NewBlowfishVariant(key []byte) *BlowfishVariant {
	b := &BlowfishVariant{}
	copy(b.P[:], blowfishT[0:18])
	for i := 0; i < 4; i++ {
		copy(b.S[i][:], blowfishT[18+i*256:18+(i+1)*256])
	}

	n := (len(key) + 3) / 4
	if n < 1 {
		n = 1
	}
	kw := make([]uint32, n)
	for i := 0; i < n; i++ {
		var v uint32
		for j := 0; j < 4; j++ {
			k := i*4 + j
			v <<= 8
			if k < len(key) {
				v |= uint32(key[k])
			}
		}
		kw[i] = v
	}
	for i := 0; i < 18; i++ {
		b.P[i] ^= kw[i%n]
	}

	var l, r uint32
	for i := 0; i < 18; i += 2 {
		lo, hi := b.G(l, r)
		b.P[i] = hi
		b.P[i+1] = lo
		l = hi
		r = lo
	}
	for bi := 0; bi < 4; bi++ {
		for i := 0; i < 256; i += 2 {
			lo, hi := b.G(l, r)
			b.S[bi][i] = hi
			b.S[bi][i+1] = lo
			l = hi
			r = lo
		}
	}
	return b
}

func (b *BlowfishVariant) F(x uint32) uint32 {
	a := (x >> 24) & 0xff
	bb := (x >> 16) & 0xff
	c := (x >> 8) & 0xff
	d := x & 0xff
	return (b.S[0][a] + b.S[1][bb]) ^ (b.S[2][c] + b.S[3][d])
}

func (b *BlowfishVariant) G(l, r uint32) (lo, hi uint32) {
	P := &b.P
	for i := 0; i < 16; i += 2 {
		l ^= P[i]
		r ^= b.F(l)
		r ^= P[i+1]
		l ^= b.F(r)
	}
	return P[16] ^ l, P[17] ^ r
}

// DecryptBlock 返回 [hi, lo]，与 RbDecrypt.cs 一致。
func (b *BlowfishVariant) DecryptBlock(cl, cr uint32) (hi, lo uint32) {
	P := &b.P
	l, r := cl, cr
	for i := 16; i > 1; i -= 2 {
		l ^= P[i+1]
		r ^= b.F(l)
		r ^= P[i]
		l ^= b.F(r)
	}
	lo = P[1] ^ l
	hi = P[0] ^ r
	return hi, lo
}

// EncryptBlock 与 DecryptBlock 互逆：输入明文两半 [hi, lo]，输出密文两半。
func (b *BlowfishVariant) EncryptBlock(hi, lo uint32) (cl, cr uint32) {
	P := &b.P
	l := lo ^ P[1]
	r := hi ^ P[0]
	for i := 2; i <= 16; i += 2 {
		l ^= b.F(r)
		r ^= P[i]
		r ^= b.F(l)
		l ^= P[i+1]
	}
	return l, r
}

// DecryptEntry 解密 .rb 包里的一个加密条目。
func DecryptEntry(data, key []byte) ([]byte, error) {
	n := len(data)
	if n < 16 {
		return nil, errors.New("entry too short")
	}
	a := be32(data, n-8)
	b := be32(data, n-4)
	if uint64(b) != uint64(n-8) || uint64(b) != ((uint64(a)+7)/8)*8 {
		return nil, errors.New("bad trailer")
	}
	bf := NewBlowfishVariant(key)
	out := make([]byte, b)
	ml := be32(blowfishIV[:], 0)
	mr := be32(blowfishIV[:], 4)
	for i := 0; uint64(i) < uint64(b); i += 8 {
		cl := be32(data, i)
		cr := be32(data, i+4)
		hi, lo := bf.DecryptBlock(cl, cr)
		v1 := ml ^ hi
		v2 := mr ^ lo
		binary.BigEndian.PutUint32(out[i:], v1)
		binary.BigEndian.PutUint32(out[i+4:], v2)
		ml = cl
		mr = cr
	}
	return out[:a], nil
}

// EncryptEntry 与 DecryptEntry 互逆：明文 → [密文][明文长度 u32][密文长度 u32]。
func EncryptEntry(plain, key []byte) []byte {
	a := len(plain)
	b := ((a + 7) / 8) * 8
	out := make([]byte, b+8)
	bf := NewBlowfishVariant(key)
	ml := be32(blowfishIV[:], 0)
	mr := be32(blowfishIV[:], 4)
	for i := 0; i < b; i += 8 {
		var pl, pr uint32
		for k := 0; k < 4; k++ {
			pl <<= 8
			if i+k < len(plain) {
				pl |= uint32(plain[i+k])
			}
			pr <<= 8
			if i+4+k < len(plain) {
				pr |= uint32(plain[i+4+k])
			}
		}
		cl, cr := bf.EncryptBlock(pl^ml, pr^mr)
		binary.BigEndian.PutUint32(out[i:], cl)
		binary.BigEndian.PutUint32(out[i+4:], cr)
		ml = cl
		mr = cr
	}
	binary.BigEndian.PutUint32(out[b:], uint32(a))
	binary.BigEndian.PutUint32(out[b+4:], uint32(b))
	return out
}