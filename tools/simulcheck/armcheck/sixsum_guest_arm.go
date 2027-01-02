//go:build arm && armprobe && sixsumprobe

package main

var sixGuest struct {
	costs         [1]sixLargest
	bounds        [guestK + 1]sixBound
	limit, energy [guestK + 1]float32
}

func guestSetup()               {}
func guestColumns(mode int) int { return ([4]int{132, 132, 33, 132})[mode] }
func guestCheck(mode, m, k, n int, a, b []int8) (over, accept, redo bool) {
	g, s := &groupGuest, &sixGuest
	r := sixChoice(k, ([4]int{0, 0, 2, 460})[mode])
	width := n/3 + 1
	p := sixPlan{rule: r, m: guestMasks(m, k, n, b), k: k, h: n / 3, q: 1, width: width,
		packed: g.packed[:k*width], delta: g.delta[:], score: g.peak[:],
		costs: s.costs[:], bounds: s.bounds[:k+1], limit: s.limit[:k+1], energy: s.energy[:k+1]}
	p.prepare(b)
	p.thresholds(0)
	energy := mode == 0 || mode == 3
	for i := range m {
		dst, raw, support, lost := guestProduct(i, k, n, width, a)
		over = over || lost
		limit := p.limit[support : support+1]
		if energy {
			limit = p.energy[support : support+1]
		}
		if p.scalar(dst, raw, 0, limit[0], energy) {
			var st sixStats
			p.repair(0, i, dst, raw, limit, p.bounds[support:], mode != 2, &st)
			if st.dots > 0 {
				redo = true
			}
			if st.passedTop == 1 && st.dots == 0 {
				accept = true
			}
		} else {
			accept = true
		}
	}
	return
}
