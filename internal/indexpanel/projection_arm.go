//go:build arm.6 && armprobe && quickprobe && !purego

package indexpanel

// The compact guest uses Projection's 64-row decoder, followed by the
// same aligned scan as the word representation. Do not claim a fused
// compact scan on this target.
func (p *Projection) pairedScan([]int32, []uint32) int { return 0 }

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
