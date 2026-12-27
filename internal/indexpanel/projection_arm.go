//go:build arm.6 && armprobe && quickprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func projectionStream(dst *int32, src *byte, table *uint32, count, id int)

// 32 rows consume an integral number of aligned words for any q.
// Keep the incomplete block on the length-checked portable path.
func (p *Projection) pairedScan(dst []int32, w []uint32) int {
	if p.groups < 3 || p.groups > 4 || p.rank < 24 || p.rank > 32 ||
		len(p.bits) == 0 || uintptr(unsafe.Pointer(&p.bits[0]))&3 != 0 {
		return 0
	}
	if p.rank == 32 {
		projectionWords(&dst[0], (*uint32)(unsafe.Pointer(&p.bits[0])), &w[0],
			p.m, 9*(p.groups-3)+8)
		return p.m
	}
	done := p.m / 32 * 32
	if done != 0 {
		projectionStream(&dst[0], &p.bits[0], &w[0], done, 8*(p.groups-3)+p.rank-24)
	}
	return done
}

//go:noescape
func projectionBlock(dst *uint32, seed uint64, delta *uint64, width int)

func roundBlockNative(dst []uint32, seed uint64, delta *uint64, width int, scalar bool) bool {
	if scalar || width < 1 {
		return false
	}
	projectionBlock(&dst[0], seed, delta, width)
	return true
}

//go:noescape
func projectionWords(dst *int32, words, table *uint32, count, id int)

func projectNative(dst []int32, words, w []uint32, groups int, starts, widths *[5]int) bool {
	if groups != 3 && groups != 4 {
		return false
	}
	q := 0
	for j := range groups {
		q += widths[j]
	}
	if q < 24 || q > 32 || len(words) == 0 {
		return false
	}
	projectionWords(&dst[0], &words[0], &w[0], len(words), 9*(groups-3)+q-24)
	return true
}
