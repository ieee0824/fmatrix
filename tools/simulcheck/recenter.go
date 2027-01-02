package main

import "fmatrix/internal/benchpair"

// Each algorithm sees the same 5-trit compression rate. The grouping
// order may differ; no float panel or row support is cached here.
type rePlan struct {
	m, k, n, h, slots int
	left              []byte
	right             [benchpair.Changes][]byte
	tables            [2][243][2]float32
	repair            *roomRepair
	good              []int32
}

type reMode int

const (
	reCenter reMode = iota
	reSupport
	reMix
	reReset
	reResetOut
	reCenterOut
	reTight
)

func (r *rowData) rePlan() *rePlan {
	if r.m < 1 || r.m > 1<<15 || r.n < 5 || r.n > 1<<15 || r.n%5 != 0 || r.k < 1 || r.k > prefixMax {
		panic("recenter shape")
	}
	h := r.n / 5
	p := &rePlan{m: r.m, k: r.k, n: r.n, h: h, slots: (h + 1) / 2, left: storePlain(r.a), repair: roomRepairTable(min(3072, r.k)), good: make([]int32, h)}
	p.tables = [2][243][2]float32{prefixTable(false), prefixTable(true)}
	for j, b := range r.b {
		p.right[j] = fifthCodes(b, r.k, r.n)
	}
	return p
}

func (mode reMode) reset() bool   { return mode == reReset || mode == reResetOut }
func (mode reMode) outside() bool { return mode == reResetOut || mode == reCenterOut }

func (p *rePlan) capacity(mode reMode) int {
	if mode.outside() {
		return rePart / 2
	}
	saved := p.slots
	if mode.reset() {
		saved = 2 * p.h
	}
	if mode == reTight {
		return (p.m*(p.n-2*p.h) - reTinyWords(p.m*p.h)) / (p.m + 2*p.h)
	}
	return p.m * (p.n - 2*p.h - saved) / (p.m + 2*p.h)
}

func (p *rePlan) panels(a, b []float32, j, at, d int, mixed bool) {
	for i := range p.m {
		readRoomPanel(a[i*d:][:d], p.left, i*p.k+at)
	}
	h := p.h
	table := &p.tables[0]
	if mixed {
		table = &p.tables[1]
	}
	for l := range d {
		x, y := b[2*h*l:][:h], b[2*h*l+h:][:h]
		for i, index := range p.right[j][(at+l)*h:][:h] {
			z := table[index]
			x[i], y[i] = z[0], z[1]
		}
	}
}

type reStats struct{ steps, calls, adds, repairs, peak int }

func (p *rePlan) fix(dst []float32, j, row int, st *reStats) {
	for col, ok := range p.good {
		if ok != 0 {
			continue
		}
		x := reRepair(p.repair, p.left, row*p.k, p.k, p.right[j], p.h, col)
		for d, y := range x {
			dst[d*p.h+col] = float32(y)
		}
		st.repairs++
	}
}
