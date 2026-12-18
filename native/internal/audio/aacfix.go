package audio

import "encoding/binary"

// 有些社区谱包（明文包）的 bgm 是别的编码器压的 AAC：每个 raw_data_block 的第一个
// 通道元素带非 0 的 element_instance_tag（例如 CPE 3）。go-aac 只按 tag 0 分配声道，
// 遇到 tag != 0 会直接报 “channel element 1.3 is not allocated”。
//
// 这里在交给解码器之前做一次原地等价改写：把每个 access unit 第一个通道元素的 4 位
// tag 清零。AAC 解码器按元素出现顺序输出声道，tag 只是实例编号，清零不改变音频内容。

// aacSampleRanges 解析 MP4 的 stbl，返回音频 track 每个 sample 在文件里的字节区间。
func aacSampleRanges(b []byte) [][2]int {
	moov := findAtom(b, "moov")
	if moov == nil {
		return nil
	}
	for _, trak := range findAllAtoms(moov, "trak") {
		mdia := findAtom(trak, "mdia")
		if mdia == nil {
			continue
		}
		hdlr := findAtom(mdia, "hdlr")
		if hdlr == nil || len(hdlr) < 12 || string(hdlr[8:12]) != "soun" {
			continue
		}
		minf := findAtom(mdia, "minf")
		if minf == nil {
			continue
		}
		stbl := findAtom(minf, "stbl")
		if stbl == nil {
			continue
		}
		stsd := findAtom(stbl, "stsd")
		if stsd == nil || len(stsd) < 16 || string(stsd[12:16]) != "mp4a" {
			continue
		}
		if ranges := sampleRanges(stbl); len(ranges) > 0 {
			return ranges
		}
	}
	return nil
}

func sampleRanges(stbl []byte) [][2]int {
	stsz := findAtom(stbl, "stsz")
	stsc := findAtom(stbl, "stsc")
	if stsz == nil || stsc == nil || len(stsz) < 12 || len(stsc) < 8 {
		return nil
	}
	constSize := int(binary.BigEndian.Uint32(stsz[4:]))
	count := int(binary.BigEndian.Uint32(stsz[8:]))
	if count <= 0 || count > 1<<24 {
		return nil
	}
	sizes := make([]int, count)
	if constSize > 0 {
		for i := range sizes {
			sizes[i] = constSize
		}
	} else {
		if len(stsz) < 12+4*count {
			return nil
		}
		for i := 0; i < count; i++ {
			sizes[i] = int(binary.BigEndian.Uint32(stsz[12+4*i:]))
		}
	}
	// stsc：每项 12 字节，first_chunk 从 1 开始
	n := int(binary.BigEndian.Uint32(stsc[4:]))
	if n <= 0 || len(stsc) < 8+12*n {
		return nil
	}
	type sc struct{ first, per int }
	scs := make([]sc, 0, n)
	for i := 0; i < n; i++ {
		base := 8 + 12*i
		scs = append(scs, sc{first: int(binary.BigEndian.Uint32(stsc[base:])), per: int(binary.BigEndian.Uint32(stsc[base+4:]))})
	}
	chunks := chunkOffsets(stbl)
	if len(chunks) == 0 {
		return nil
	}
	out := make([][2]int, 0, count)
	si := 0
	for ci := 0; ci < len(chunks) && si < count; ci++ {
		per := 0
		for _, e := range scs {
			if e.first <= ci+1 {
				per = e.per
			}
		}
		if per <= 0 {
			break
		}
		off := chunks[ci]
		for k := 0; k < per && si < count; k++ {
			end := off + sizes[si]
			if off < 0 || end > len(stblAllData) || end < off {
				return out
			}
			out = append(out, [2]int{off, end})
			off = end
			si++
		}
	}
	return out
}

// stblAllData 是正在处理的整个 MP4 字节（sample 偏移是文件绝对偏移）。
// 为了不改签名，用包级变量在 NormalizeAACElementTags 期间临时设置。
var stblAllData []byte

func chunkOffsets(stbl []byte) []int {
	if co := findAtom(stbl, "stco"); co != nil && len(co) >= 8 {
		n := int(binary.BigEndian.Uint32(co[4:]))
		if n > 0 && len(co) >= 8+4*n {
			out := make([]int, n)
			for i := 0; i < n; i++ {
				out[i] = int(binary.BigEndian.Uint32(co[8+4*i:]))
			}
			return out
		}
	}
	if co := findAtom(stbl, "co64"); co != nil && len(co) >= 8 {
		n := int(binary.BigEndian.Uint32(co[4:]))
		if n > 0 && len(co) >= 8+8*n {
			out := make([]int, n)
			for i := 0; i < n; i++ {
				out[i] = int(binary.BigEndian.Uint64(co[8+8*i:]))
			}
			return out
		}
	}
	return nil
}

// findAtom 在容器正文里找第一个指定类型的 atom，返回其正文（不含 8 字节头）。
func findAtom(b []byte, typ string) []byte {
	all := findAllAtoms(b, typ)
	if len(all) == 0 {
		return nil
	}
	return all[0]
}

// findAllAtoms 返回容器里所有指定类型 atom 的正文。
func findAllAtoms(b []byte, typ string) [][]byte {
	var out [][]byte
	for off := 0; off+8 <= len(b); {
		size := int(binary.BigEndian.Uint32(b[off:]))
		name := string(b[off+4 : off+8])
		if size == 1 {
			if off+16 > len(b) {
				return out
			}
			size = int(binary.BigEndian.Uint64(b[off+8:]))
		}
		if size < 8 || off+size > len(b) {
			return out
		}
		if name == typ {
			out = append(out, b[off+8:off+size])
		}
		off += size
	}
	return out
}

// NormalizeAACElementTags 把每个 AAC access unit 第一个通道元素的 element_instance_tag
// 清零（等价改写，不改变解码结果），返回可解码的新字节。解析失败时原样返回。
func NormalizeAACElementTags(data []byte) []byte {
	prev := stblAllData
	stblAllData = data
	ranges := aacSampleRanges(data)
	stblAllData = prev
	if len(ranges) == 0 {
		return data
	}
	out := append([]byte{}, data...)
	patched := 0
	for _, r := range ranges {
		if r[0] < 0 || r[1] > len(out) || r[0] >= r[1] {
			continue
		}
		b := out[r[0]]
		typ := b >> 5 // 0=SCE 1=CPE 2=CCE 3=LFE 4=DSE 5=PCE 6=FIL 7=END
		if typ > 3 {
			continue // 不是通道元素开头，保持原样
		}
		if tag := (b >> 1) & 0x0f; tag != 0 {
			out[r[0]] = b & 0xe1 // 保留高 3 位(类型) 与最低 1 位，tag 清零
			patched++
		}
	}
	if patched == 0 {
		return data
	}
	return out
}