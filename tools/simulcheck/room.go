package main

import "fmatrix/internal/benchpair"

// The inputs are retained only as five trits per byte. The two small
// right lookup tables depend on the shape, not the particular inputs.
type roomPlan struct {
	roomLayout
	rule        *ladderPlan
	left        []byte
	right       [benchpair.Changes][]byte
	values      [256][2]float32
	rescue      *roomRepair
	uniformRows int
}
type roomStats struct {
	calls, peak, groups int
}

func (r *rowData) roomPlan() *roomPlan {
	v := newRoom(r.m, r.k, r.n)
	if !v.fits() {
		panic("output too small for one live panel")
	}
	rule := ladderChoice(r.k, 2, true)
	if rule.q <= r.k {
		panic("workspace base too small")
	}
	h := r.n / 5
	p := &roomPlan{roomLayout: v, rule: &ladderPlan{v: rule, h: h, good: make([]int32, h)},
		left: storePlain(r.a), rescue: roomRepairTable(r.k), uniformRows: v.uniform()}
	for j, b := range r.b {
		p.right[j] = fifthCodes(b, r.k, r.n)
	}
	p.prepareRoomTables()
	return p
}

func (p *roomPlan) prepareRoomTables() {
	rule := p.rule.v
	for i := range 243 {
		var t [7]int
		for j, x := range tritTable[i] {
			t[j] = int(x)
		}
		z := rule.encode(t)
		p.values[i] = [2]float32{float32(z[0]) * scaledUnit, float32(z[1]) * scaledUnit}
	}
}

func (p *roomPlan) rightPanel(dst []float32, j int) {
	h := p.n / 5
	for i := range p.k {
		x, y := dst[i*p.l:][:h], dst[i*p.l+h:][:h]
		for a, c := range p.right[j][i*h:][:h] {
			w := p.values[c]
			x[a], y[a] = w[0], w[1]
		}
	}
}

// A rejected lane may already have overwritten its original pair.
// Use the compressed inputs to reconstruct all five answers directly.
func (p *roomPlan) fix(j, row int, out []float32, s *roomStats) {
	h := p.n / 5
	for col, ok := range p.rule.good {
		if ok != 0 {
			continue
		}
		var total int64
		for k := range p.k {
			i := row*p.k + k
			a := int64(tritTable[p.left[i/5]][i%5])
			total += a * p.rescue.lookup[p.right[j][k*h+col]]
		}
		x := p.rescue.restore(total)
		for i, y := range x {
			out[i*h+col] = float32(y)
		}
		s.groups++
	}
}
