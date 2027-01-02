//go:build arm && armprobe && sidonprobe

package main

var sidonGuest struct {
	codes [2]sidonCode
	gram  [1]int
	radii [guestK + 1]float32
	good  [2]int32
}

func guestSetup() {
	sidonGuest.codes[0] = sidonWeights()
	sidonGuest.codes[1] = cubicWeights()
}
func guestColumns(mode int) int { return ([4]int{132, 132, 22, 141})[mode] }
func guestCheck(mode, m, k, n int, a, b []int8) (over, accept, redo bool) {
	g := &groupGuest
	mask := guestMasks(m, k, n, b)
	var p sidonPlan
	var e elevenPlan
	width := n/3 + 1
	if mode == 2 {
		width = 4 * (n / 11)
		e = elevenPlan{masks: mask, k: k, h: n / 11, packed: g.packed[:k*width], good: sidonGuest.good[:n/11]}
		e.prepare(b)
	} else {
		p = sidonPlan{m: mask, code: sidonGuest.codes[mode&1], k: k, h: n / 3, q: 1, span: n / 3, width: width, packed: g.packed[:k*width], delta: g.delta[:], peak: g.peak[:], gram: sidonGuest.gram[:], radii: sidonGuest.radii[:k+1]}
		p.prepare(b)
		p.bounds(0)
	}
	for i := range m {
		dst, raw, support, lost := guestProduct(i, k, n, width, a)
		over = over || lost
		var st sidonStats
		if mode == 2 {
			for j := range e.good {
				e.good[j] = 0
				if e.tail(dst, raw, j, support) {
					e.good[j] = -1
					accept = true
				}
			}
			e.repair(0, i, dst, raw, &st)
		} else {
			radii := p.radii[support : support+1]
			if p.scalar(dst, raw, 0, radii[0]) {
				p.repair(0, i, dst, raw, radii, false, &st)
			} else {
				accept = true
			}
		}
		if st.dots > 0 {
			redo = true
		}
	}
	return
}
