package main

// A main dot is allowed to have more than 2^24 total absolute mass.
// The observed result, plus this mass, must not exceed twice 2^24.
// See docs/POST_BOUND.md. A second limit keeps split products exact.
// Each row may also need a runtime test on one or both residues.
type peakLimit struct {
	raw, low, mid int
}

type peakPlan struct {
	*carryRows
	masks                     *overlapMasks
	wideCheck                 bool
	limits                    []peakLimit
	checkMass                 []int
	bad                       []bool
	volume, maxCheck, guarded int
}

type peakStats struct {
	carryStats
	supportStats
	rescans, raw, digits, aux, bypass, direct int
}

// Both policies use the same main spacing. The larger m spends more
// check rows to leave extra room for carries. K ranges are hypotheses,
// not claims that a policy or a spacing is optimal.
func peakChoice(k int, room bool) (b, m, g int) {
	switch {
	case k <= 512:
		b, m, g = 255, 2, 11
	case k <= 768:
		b, m, g = 231, 3, 7
	case k <= 1024:
		b, m, g = 201, 4, 6
	default:
		b, m, g = 187, 5, 5
	}
	if room {
		m++
		g = map[int]int{3: 7, 4: 6, 5: 5, 6: 4}[m]
	}
	return
}

func (r *rowData) peakPlan(room bool) *peakPlan {
	return r.packedPeak(room, nil, false)
}

func (r *rowData) packedPeak(room bool, masks *overlapMasks, wideCheck bool) *peakPlan {
	p := r.makePeakPlan(room, masks, wideCheck)
	if wideCheck && p.carryRows == nil {
		return r.makePeakPlan(room, masks, false)
	}
	return p
}

func (r *rowData) makePeakPlan(room bool, masks *overlapMasks, wideCheck bool) *peakPlan {
	if r.m < 1 || r.n < 1 || r.k < 1 || r.k > 2047 {
		panic("peak shape")
	}
	b, m, g := peakChoice(r.k, room)
	h, k := (r.m+2)/3, r.k
	q := (h + g - 1) / g
	p := &peakPlan{carryRows: &carryRows{h: h, weight: make([]int, 3*h), left: make([]float32, (h+q)*k),
		product: make([]float32, (h+q)*r.n), verify: make([]float32, r.n), packets: make([]carryPacket, 0, q)},
		masks: masks, wideCheck: wideCheck, limits: make([]peakLimit, h), checkMass: make([]int, q), bad: make([]bool, r.n)}
	for i := range r.m {
		for _, x := range r.a[i*k:][:k] {
			p.weight[i] += int(x & 1)
		}
	}
	bound := b/2 + 4
	for i := range h {
		total := 0
		for l := range k {
			v := int(r.a[i*k+l])
			if i+h < r.m {
				v += b * int(r.a[(i+h)*k+l])
			}
			if i+2*h < r.m {
				v += b * b * int(r.a[(i+2*h)*k+l])
			}
			p.left[i*k+l] = float32(v)
			total += oddAbs(v)
		}
		lim := peakLimit{min((1<<24)-512, 1<<25-total), m*b - 1 - p.weight[i], m*b - m - p.weight[i+h]}
		if min(lim.raw, lim.low, lim.mid) < 0 {
			return &peakPlan{}
		}
		if min(lim.low, lim.mid) < bound {
			p.guarded++
		}
		p.limits[i] = lim
		p.volume = max(p.volume, total)
	}
	for first := 0; first < h; first += g {
		size := min(g, h-first)
		t := 1
		for range size {
			t *= m
		}
		u := checkCoefficient(t, m, b, wideCheck)
		pk := carryPacket{first, size, b, m, t, u}
		scale := (t - 1) / (m - 1) * (u + 1)
		if bound*scale > 1<<24 {
			panic("peak check too large")
		}
		mass := 0
		index := len(p.packets)
		for l := range k {
			z := 0
			for i := first + size - 1; i >= first; i-- {
				v := -u * int(r.a[i*k+l])
				if i+h < r.m {
					v += int(r.a[(i+h)*k+l])
				}
				z = z*m + v
			}
			mass += oddAbs(z)
			p.left[(h+index)*k+l] = float32(z)
		}
		// On a match, the provisional bound certifies the observed
		// check without scanning a second time. On a mismatch the
		// actual observed value must be tested independently.
		if mass+bound*scale > 1<<25 {
			return &peakPlan{}
		}
		p.checkMass[index] = mass
		p.maxCheck = max(p.maxCheck, mass)
		p.packets = append(p.packets, pk)
	}
	return p
}

// Never allow an unproved provisional digit to influence a decision
// on its lane. A lane is just one output column in this packet.
func (p *peakPlan) flag(i, right int, raw, lo, mid []float32, st *peakStats) {
	v := p.limits[i]
	st.rescans++
	for j, x := range raw {
		mass := oddAbs(int(x)) > v.raw
		digit := oddAbs(int(lo[j])) > v.low || oddAbs(int(mid[j])) > v.mid
		if mass {
			st.raw++
		}
		if digit {
			st.digits++
		}
		if (mass || digit) && !p.bad[j] {
			if p.masks != nil {
				pk := p.packets[0]
				a, b := [3]int{i, i + p.h, i + 2*p.h}, [3]int{j, j, j}
				if p.masks.certify(right, a, b, pk.b, pk.m, mass, digit, int(x), int(lo[j]), int(mid[j]), &st.supportStats) {
					continue
				}
			}
			p.bad[j] = true
		}
	}
}

func (p *peakPlan) finish(r *rowData, dst []float32, j, index int, observed []float32, st *peakStats) {
	pk := p.packets[index]
	for col, x := range observed {
		if !p.bad[col] && x == p.verify[col] {
			continue
		}
		if oddAbs(int(x)) > 1<<25-p.checkMass[index] {
			st.aux++
			p.bad[col] = true
		}
		if !p.bad[col] {
			p.repair(r, pk, dst, j, col, int(x)-int(p.verify[col]), &st.carryStats)
			continue
		}
		st.bypass++
		p.bad[col] = false
		for i := pk.first; i < pk.first+pk.count; i++ {
			for row := i; row < r.m; row += p.h {
				dst[row*r.n+col] = float32(carryDot(r, j, row, col, &st.carryStats))
				st.direct++
			}
		}
	}
}
