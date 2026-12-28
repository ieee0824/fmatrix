//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var half512Checked bool

const half512Rows = 3*256 + 4

// Group order within each tile. In the first tile, 0 and 128 occur
// once and 1..127 twice. The next two have 256 equal widths. The
// final partial tile has an ordinary empty group and a long last row.
func half512Width(i int) int {
	switch {
	case i < 256:
		return (i + 1) >> 1
	case i < 512:
		return 1
	case i < 768:
		return 0
	default:
		return [...]int{0, 1, 3, 128}[i-768]
	}
}

// Build both streams independently of the production packer. Output
// positions run backwards inside each tile, so a missing scatter fails.
func half512Fixture(src []byte, tab []uint32, expected []int32, grouped bool) int {
	var seen [512]bool
	lo, hi := 0, len(src)
	row := func(pos, width int) {
		var sum [4]uint16
		for k := range 4 {
			sum[k] = uint16(tab[k/2] >> (16 * (k & 1)))
		}
		for j := range width {
			id := 1 + (127*pos+j)%511
			seen[id] = true
			src[lo], src[lo+1] = byte(id*8), byte(id>>5)
			lo += 2
			for k := range 4 {
				sum[k] += uint16(tab[id*2+k/2] >> (16 * (k & 1)))
			}
		}
		for k, v := range sum {
			expected[4*pos+k] = int32(int16(v))
		}
	}
	for base := 0; base < half512Rows; base += 256 {
		n := min(256, half512Rows-base)
		if !grouped {
			for i := range n {
				t := half512Width(base + n - 1 - i)
				hi--
				src[hi] = byte(t)
				row(base+i, t)
			}
			continue
		}
		hi--
		groups := hi
		src[groups] = 0
		for i := 0; i < n; {
			t := half512Width(base + i)
			end := i + 1
			for end < n && half512Width(base+end) == t {
				end++
			}
			src[groups]++
			hi -= 2
			src[hi+1], src[hi] = byte(t), byte(end-i-1)
			for ; i < end; i++ {
				pos := n - 1 - i
				hi--
				src[hi] = byte(pos)
				row(base+pos, t)
			}
		}
	}
	for _, present := range seen[1:] {
		if !present {
			return 0
		}
	}
	if lo > hi {
		return 0
	}
	return lo + copy(src[lo:], src[hi:])
}

// CheckHalf512ARM tests both sides of a word boundary, all table
// offsets, every jump target, signed halfword lanes and output guards.
func CheckHalf512ARM() bool {
	if half512Checked {
		return true
	}
	const guard = 0x14725836
	storage := make([]uint32, 1028)
	at := 1
	if uintptr(unsafe.Pointer(&storage[at]))&7 != 0 {
		at++
	}
	tab := storage[at : at+1024]
	storage[at-1], storage[at+1024] = guard, guard
	for j := range tab {
		tab[j] = uint32(j)*0x539de731 + 0x1a7f8001
	}
	tab[0], tab[1] = 0x7fff8000, 0xffff0001
	payload := make([]byte, 35016)
	start := 4 + int(-uintptr(unsafe.Pointer(&payload[0]))&3)
	expected := make([]int32, half512Rows*4)
	got := make([]int32, half512Rows*4+2)
	for _, skew := range [...]int{0, 2} {
		off := start + skew
		src := payload[off : off+35000]
		for trial, scan := range [...]func(*int32, *byte, *uint32, int){pairsSerialARM, pairsHalfARM} {
			size := half512Fixture(src, tab, expected, trial != 0)
			if size == 0 || uintptr(unsafe.Pointer(&src[0]))&3 != uintptr(skew) {
				return false
			}
			for j := range got {
				got[j] = guard
			}
			payload[off-1], src[size] = 0xa5, 0x5a
			scan(&got[1], &src[0], &tab[0], size)
			if got[0] != guard || got[len(got)-1] != guard ||
				storage[at-1] != guard || storage[at+1024] != guard ||
				payload[off-1] != 0xa5 || src[size] != 0x5a {
				return false
			}
			for j, want := range expected {
				if got[j+1] != want {
					return false
				}
			}
		}
	}
	// A corrupt width must not be used to jump outside the unrolled
	// scan. No other malformed fields are accepted at the public API.
	src := payload[start+2:]
	for i := range 6 {
		got[i] = guard
	}
	for t := 129; t <= 255; t++ {
		src[0] = byte(t)
		pairsSerialARM(&got[1], &src[0], &tab[0], 1)
		src[0], src[1], src[2], src[3] = 0, 0, byte(t), 1
		pairsHalfARM(&got[1], &src[0], &tab[0], 4)
		for _, v := range got[:6] {
			if v != guard {
				return false
			}
		}
	}
	half512Checked = true
	return true
}
