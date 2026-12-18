package rb

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"sort"
	"time"
)

// zip 读写：写路径逐字节复刻 fflate 0.8.4 的 zipSync(data, {level:0})；
// 读路径支持 fflate unzipSync 能读的 stored / deflate 条目。

// ZipEntry 是保序的 zip 条目集合（对应 JS 对象/Record 的插入顺序）。
type ZipEntry struct {
	Name string
	Data []byte
}

// OrderedBytes 是保序的 name → bytes 映射。
type OrderedBytes struct {
	Keys []string
	M    map[string][]byte
}

// NewOrderedBytes 创建空集合。
func NewOrderedBytes() *OrderedBytes {
	return &OrderedBytes{M: map[string][]byte{}}
}

// Set 存在则原位替换，不存在则追加到末尾（与 JS 对象赋值一致）。
func (o *OrderedBytes) Set(name string, data []byte) {
	if o.M == nil {
		o.M = map[string][]byte{}
	}
	if _, ok := o.M[name]; !ok {
		o.Keys = append(o.Keys, name)
	}
	o.M[name] = data
}

// Get 读取条目。
func (o *OrderedBytes) Get(name string) ([]byte, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.M[name]
	return v, ok
}

// SortedKeys 返回排序后的键。
func (o *OrderedBytes) SortedKeys() []string {
	keys := append([]string{}, o.Keys...)
	sort.Strings(keys)
	return keys
}

// ZipStore 生成 level=0 的 zip，布局与 fflate zipSync 一致。
func ZipStore(entries *OrderedBytes) []byte {
	return ZipStoreAt(entries, time.Now())
}

// ZipStoreAt 用给定时间生成 level=0 的 zip（测试可注入固定时间）。
func ZipStoreAt(entries *OrderedBytes, now time.Time) []byte {
	type fileRec struct {
		name []byte
		data []byte
		crc  uint32
		utf8 bool
		off  uint32
	}
	files := make([]fileRec, 0, len(entries.Keys))
	offset := 0
	for _, name := range entries.Keys {
		data := entries.M[name]
		nb := []byte(name)
		utf8 := len(nb) != utf16Len(name)
		sum := crc32.ChecksumIEEE(data)
		files = append(files, fileRec{name: nb, data: data, crc: sum, utf8: utf8, off: uint32(offset)})
		offset += 30 + len(nb) + len(data)
	}
	cdSize := 0
	for _, f := range files {
		cdSize += 46 + len(f.name)
	}
	out := make([]byte, offset+cdSize+22)
	dosTime := uint16((now.Hour() << 11) | (now.Minute() << 5) | (now.Second() >> 1))
	y := now.Year() - 1980
	dosDate := uint16((y << 9) | (int(now.Month()) << 5) | now.Day())

	// 本地文件头 + 数据
	p := 0
	for _, f := range files {
		le := binary.LittleEndian
		le.PutUint32(out[p:], 0x04034b50)
		le.PutUint16(out[p+4:], 20)
		out[p+6] = 0
		out[p+7] = 0
		if f.utf8 {
			out[p+7] = 8
		}
		le.PutUint16(out[p+8:], 0) // stored
		le.PutUint16(out[p+10:], dosTime)
		le.PutUint16(out[p+12:], dosDate)
		le.PutUint32(out[p+14:], f.crc)
		le.PutUint32(out[p+18:], uint32(len(f.data)))
		le.PutUint32(out[p+22:], uint32(len(f.data)))
		le.PutUint16(out[p+26:], uint16(len(f.name)))
		le.PutUint16(out[p+28:], 0)
		p += 30
		copy(out[p:], f.name)
		p += len(f.name)
		copy(out[p:], f.data)
		p += len(f.data)
	}
	// 中央目录
	for _, f := range files {
		le := binary.LittleEndian
		le.PutUint32(out[p:], 0x02014b50)
		out[p+4] = 20 // version made by
		out[p+5] = 0  // os
		le.PutUint16(out[p+6:], 20)
		out[p+8] = 0
		out[p+9] = 0
		if f.utf8 {
			out[p+9] = 8
		}
		le.PutUint16(out[p+10:], 0)
		le.PutUint16(out[p+12:], dosTime)
		le.PutUint16(out[p+14:], dosDate)
		le.PutUint32(out[p+16:], f.crc)
		le.PutUint32(out[p+20:], uint32(len(f.data)))
		le.PutUint32(out[p+24:], uint32(len(f.data)))
		le.PutUint16(out[p+28:], uint16(len(f.name)))
		le.PutUint16(out[p+30:], 0) // extra
		le.PutUint16(out[p+32:], 0) // comment
		le.PutUint16(out[p+34:], 0) // disk
		le.PutUint16(out[p+36:], 0) // internal attrs
		le.PutUint32(out[p+38:], 0) // external attrs
		le.PutUint32(out[p+42:], f.off)
		p += 46
		copy(out[p:], f.name)
		p += len(f.name)
	}
	// EOCD
	le := binary.LittleEndian
	le.PutUint32(out[p:], 0x06054b50)
	le.PutUint16(out[p+8:], uint16(len(files)))
	le.PutUint16(out[p+10:], uint16(len(files)))
	le.PutUint32(out[p+12:], uint32(cdSize))
	le.PutUint32(out[p+16:], uint32(offset))
	return out
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xffff {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// Unzip 读取 zip 条目（保序，支持 stored 与 deflate）。
func Unzip(data []byte) (*OrderedBytes, error) {
	if len(data) < 22 {
		return nil, errors.New("zip too short")
	}
	// 从尾部查找 EOCD
	eocd := -1
	for i := len(data) - 22; i >= 0 && i >= len(data)-22-65535; i-- {
		if binary.LittleEndian.Uint32(data[i:]) == 0x06054b50 {
			eocd = i
			break
		}
	}
	if eocd < 0 {
		return nil, errors.New("not a zip")
	}
	le := binary.LittleEndian
	count := int(le.Uint16(data[eocd+10:]))
	cdOff := int(le.Uint32(data[eocd+16:]))
	out := NewOrderedBytes()
	p := cdOff
	for i := 0; i < count; i++ {
		if p+46 > len(data) || le.Uint32(data[p:]) != 0x02014b50 {
			return nil, errors.New("bad central directory")
		}
		flags := le.Uint16(data[p+8:])
		method := le.Uint16(data[p+10:])
		csize := int(le.Uint32(data[p+20:]))
		nameLen := int(le.Uint16(data[p+28:]))
		extraLen := int(le.Uint16(data[p+30:]))
		commentLen := int(le.Uint16(data[p+32:]))
		localOff := int(le.Uint32(data[p+42:]))
		name := string(data[p+46 : p+46+nameLen])
		p += 46 + nameLen + extraLen + commentLen
		if localOff+30 > len(data) || le.Uint32(data[localOff:]) != 0x04034b50 {
			return nil, errors.New("bad local header")
		}
		lNameLen := int(le.Uint16(data[localOff+26:]))
		lExtraLen := int(le.Uint16(data[localOff+28:]))
		start := localOff + 30 + lNameLen + lExtraLen
		if start+csize > len(data) {
			return nil, errors.New("zip data out of range")
		}
		raw := data[start : start+csize]
		var body []byte
		switch method {
		case 0:
			body = append([]byte{}, raw...)
		case 8:
			fr := flate.NewReader(bytes.NewReader(raw))
			b, err := io.ReadAll(fr)
			fr.Close()
			if err != nil {
				return nil, err
			}
			body = b
		default:
			return nil, errors.New("unsupported zip compression")
		}
		_ = flags
		out.Set(name, body)
	}
	return out, nil
}