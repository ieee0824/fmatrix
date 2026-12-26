//go:build !armprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func pairedRows(dst *int32, masks *byte, table *uint32, count, id int)

func (p *Projection) pairedScan(dst []int32, w []uint32) int {
	if len(p.words) > 0 {
		data := unsafe.Slice((*byte)(unsafe.Pointer(&p.words[0])), 4*p.m)
		return pairedNative(dst, data, w, p.m, p.rank, p.groups, 32)
	}
	return pairedNative(dst, p.bits, w, p.m, p.rank, p.groups, p.rank)
}

func pairedNative(dst []int32, data []byte, w []uint32, m, q, g, stride int) int {
	if stride == 24 && q >= 19 && q <= 21 && g >= 2 && g <= 4 {
		if m >= 4 {
			pairedRows(&dst[0], &data[0], &w[0], m/4, 75+(q-19)*3+g-2)
		}
		return m / 4 * 4
	}
	if g < 3 || g > 5 || q < 24 || q > 40 {
		return 0
	}
	// IDs match the generator. In particular q=32 compact and padded
	// records are exactly the same data and use exactly the same scan.
	block, id := 2, 0
	switch stride {
	case 40:
		if q < 33 {
			return 0
		}
		id = 17 + q - 33
	case 32:
		if q > 32 {
			return 0
		}
		id = q - 24
	default:
		if q != stride || q >= 32 {
			return 0
		}
		block = 4
		if q%2 != 0 {
			block = 8
		}
		id = 9 + q - 24
	}
	count := m / block
	if count > 0 {
		pairedRows(&dst[0], &data[0], &w[0], count, 3*id+g-3)
	}
	return count * block
}

//go:noescape
func projectionRows(dst *int32, words, table *uint32, rows, groups int, starts, widths *[5]int)

func projectNative(dst []int32, words, w []uint32, groups int, starts, widths *[5]int) bool {
	projectionRows(&dst[0], &words[0], &w[0], len(words), groups, starts, widths)
	return true
}
