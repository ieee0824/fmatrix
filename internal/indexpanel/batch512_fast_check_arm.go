//go:build !zeroprobe && arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var batch512FastChecked bool

// CheckBatchFast512ARM covers each helper before timing. Use typed
// guard words to guarantee alignment of the three byte streams.
func CheckBatchFast512ARM() bool {
	if batch512FastChecked {
		return true
	}
	var s, ref batch512Tile
	if !CheckBatch512ARM() || unsafe.Offsetof(s.b) != 0 || unsafe.Offsetof(s.width) != 5280 ||
		unsafe.Offsetof(s.old) != 5536 || unsafe.Offsetof(s.bin) != 6304 || unsafe.Offsetof(s.tail) != 7078 ||
		unsafe.Sizeof(s.bin[0]) != 6 || unsafe.Offsetof(s.bin[0].front) != 2 || unsafe.Offsetof(s.bin[0].back) != 4 ||
		unsafe.Sizeof(batch512FastMap{}) > unsafe.Sizeof(s.b) || unsafe.Alignof(batch512FastMap{}) > unsafe.Alignof(s.b) {
		return false
	}
	const words = 32*43 + 2
	var stage, want, out [words]uint32
	for trial := 0; trial < 18; trial++ {
		n := 32
		if trial >= 15 {
			n = [...]int{1, 2, 31}[trial-15]
		}
		first := 0
		if trial&1 != 0 {
			first = 256 - n
		}
		clear(s.bin[:])
		for i := range n {
			t := (i + 32*trial) % 129
			h := min(t, 128-t)
			switch trial {
			case 0:
				t, h = 0, 0
			case 1, 15, 16:
				t = 1 + (i & 1)
				h = (i / 2) % (t + 1)
			case 2:
				t, h = 128, 0
			case 3:
				t, h = 64, 64
			case 4, 5, 6, 7, 8:
				t, h = (i+32*(trial-4))%129, 0
			case 14, 17:
				t = i % 9
				h = (i / 3) % (t + 1)
			}
			l := t - h
			s.b.cursor[i], s.b.high[i] = uint32(l), byte(h)
			for j := range l {
				s.b.row[i][j] = byte(255 - l + j)
			}
			for j := range h {
				s.b.row[i][127-j] = byte(256 - h + j)
			}
		}
		ref = s
		size, terms := ref.fastMeasureGo(first, n)
		if b, t := s.fastMeasure(first, n); b != size || t != terms || s.width != ref.width ||
			s.old != ref.old || s.bin != ref.bin {
			return false
		}
		for j := range stage {
			stage[j], want[j], out[j] = 0x77aabb33, 0x77aabb33, 0x77aabb33
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(&stage[1])), size)
		gold := unsafe.Slice((*byte)(unsafe.Pointer(&want[1])), size)
		dst := unsafe.Slice((*byte)(unsafe.Pointer(&out[1])), size)
		if size != 0 {
			ref.fastWordsGo(gold, first, n)
			s.fastWords(src, first, n)
			if stage != want {
				return false
			}
		}
		ref.layout(n, true)
		s.layout(n, true)
		for j := range want {
			want[j] = 0x77aabb33
		}
		ref.fastPlaceGo(gold, src, first, first+n)
		k := first + n/2
		cut := size
		for i := first; i < k; i++ {
			cut -= int(s.old[i])
		}
		if k > first {
			s.fastPlace(dst, src[cut:], first, k)
		}
		s.fastPlace(dst, src[:cut], k, first+n)
		if out != want || s.bin != ref.bin || s.tail != ref.tail ||
			stage[0] != 0x77aabb33 || stage[1+size/4] != 0x77aabb33 {
			return false
		}
	}
	batch512FastChecked = true
	return true
}
