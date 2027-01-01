package main

// A common odd radix makes the two digit inequalities unconditional.
type lanePlan struct {
	*stripePlan
	masks     *overlapMasks
	limits    []float32
	checkMass []int
	bad       []bool
	room      bool
}

func (r *rowData) lanePlan(j int, masks *overlapMasks, room bool) *lanePlan {
	p := r.makeLanes(j, masks, room)
	if p.stripePlan == nil && !room {
		return r.makeLanes(j, masks, true)
	}
	return p
}
func (r *rowData) makeLanes(j int, masks *overlapMasks, room bool) *lanePlan {
	if r.m < 1 || r.n < 1 || r.k < 1 || r.k > 2047 {
		panic("lane shape")
	}
	h, k, n := r.n/3, r.k, r.n
	if n%3 != 0 || h < 2 {
		return &lanePlan{}
	}
	b, m, g := peakChoice(k, room)
	weight := masks.columns[j]
	low, mid := 0, 0
	for i := range h {
		low, mid = max(low, weight[i]), max(mid, weight[h+i])
	}
	for b <= 255 && min(m*b-1-low, m*b-m-mid) < b/2+4 {
		b += 2
	}
	if b > 255 {
		return &lanePlan{}
	}
	g = min(g, h)
	q := (h + g - 1) / g
	if aligned := (q + 15) &^ 15; 2*aligned <= h {
		q = aligned
	}
	if 2*q > h {
		return &lanePlan{}
	}
	t := 1
	for range g {
		t *= m
	}
	u := checkCoefficient(t, m, b, true)
	bound := (b/2 + 4) * ((t - 1) / (m - 1)) * (u + 1)
	if bound > 1<<24 {
		return &lanePlan{}
	}
	p := &lanePlan{stripePlan: &stripePlan{h: h, q: q, width: h + q, packet: carryPacket{0, g, b, m, t, u},
		weight: weight, packed: make([]float32, k*(h+q)), scratch: make([]float32, h+q), verify: make([]float32, q)},
		masks: masks, limits: make([]float32, h), checkMass: make([]int, q), bad: make([]bool, q), room: room}
	mass := make([]int, h)
	if !p.packBounded(r.b[j], k, n, mass, p.checkMass, (1<<25)-bound) {
		return &lanePlan{}
	}
	for i, a := range mass {
		if a > 1<<25 {
			return &lanePlan{}
		}
		p.limits[i] = float32(min((1<<24)-512, (1<<25)-a))
	}
	return p
}

func (p *lanePlan) flagRow(v []float32, j, row int, st *peakStats) {
	st.rescans++
	rows := [3]int{row, row, row}
	for i, x := range v[:p.h] {
		if oddAbs(int(x)) <= int(p.limits[i]) {
			continue
		}
		st.raw++
		lane := i % p.q
		if p.bad[lane] {
			continue
		}
		cols := [3]int{i, i + p.h, i + 2*p.h}
		if !p.masks.certify(j, rows, cols, p.packet.b, p.packet.m, true, false, int(x), 0, 0, &st.supportStats) {
			p.bad[lane] = true
		}
	}
}

func (p *lanePlan) finishRow(r *rowData, j, row int, dst, got []float32, st *peakStats) {
	for lane, x := range got {
		if !p.bad[lane] && x == p.verify[lane] {
			continue
		}
		if oddAbs(int(x)) > (1<<25)-p.checkMass[lane] {
			st.aux++
			p.bad[lane] = true
		}
		if !p.bad[lane] {
			p.repair(r, j, row, lane, dst, int(x)-int(p.verify[lane]), &st.carryStats)
			continue
		}
		st.bypass++
		p.bad[lane] = false
		for i := lane; i < p.h; i += p.q {
			for col := i; col < r.n; col += p.h {
				dst[col] = float32(p.masks.direct(j, row, col))
				st.direct++
				st.dots++
			}
		}
	}
}
