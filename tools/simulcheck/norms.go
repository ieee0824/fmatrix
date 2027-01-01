package main

import "fmatrix/internal/benchpair"

type normPlan struct {
	m, k, h int
	v       normRule
	parts   []segment
	table   []*roomRepair
	code    [benchpair.Changes][]byte
	packed  [benchpair.Changes][]float32
	raw     []float32
	good    []int32
}
type normStats struct {
	alerts, bad, recovered, repairs int
	extra                           int64
}

func (r *rowData) normPlan(wider bool, block int) *normPlan {
	if r.n < 5 || r.n%5 != 0 || block < 1 {
		panic("norm shape")
	}
	v := normChoice(r.k, wider)
	p := &normPlan{m: r.m, k: r.k, h: r.n / 5, v: v, parts: segments(r.a, r.m, r.k, twistDepth)}
	p.good = make([]int32, p.h)
	p.raw = make([]float32, v.parts*min(block, p.m)*2*p.h)
	for j, b := range r.b {
		c, t := v.digit.pack(b, r.k, p.h)
		p.code[j], p.packed[j] = c.bytes, t
	}
	for _, part := range p.parts {
		p.table = append(p.table, roomRepairTable(part.end-part.begin))
	}
	return p
}

// Evaluate the guard independently for scalar tails. An integer
// accumulator also handles the case where two raw floats would sum
// outside the finite range, in which case normRaw retries this lane.
func (p *normPlan) tail(input [][]float32, out []float32, col, lim int, mode normMode) bool {
	var sum [5]int
	var r, s, score int
	for _, row := range input {
		raw, ok := twistRead(row[col], row[p.h+col])
		if !ok {
			return false
		}
		r += int(raw[0])
		s += int(raw[1])
		if mode == normRaw && max(oddAbs(r), oddAbs(s)) >= 1<<24 {
			return false
		}
		x, _ := p.v.part(int(raw[0]), int(raw[1]), 0)
		if mode == normEach {
			if max(oddAbs(x[0]), oddAbs(x[1]), oddAbs(x[2])) >= lim {
				return false
			}
		} else {
			for j := range 3 {
				score += x[j] * x[j]
			}
		}
		for j, a := range x {
			sum[j] += a
		}
	}
	if mode != normEach && score >= lim {
		return false
	}
	for j, a := range sum {
		out[j*p.h+col] = float32(a)
	}
	return true
}

func (p *normPlan) repair(input [][]float32, out, a []float32, row, j int, s *normStats) {
	for col, valid := range p.good {
		if valid != 0 {
			continue
		}
		s.alerts++
		var sum [5]int
		recovered := true
		for i, u := range input {
			part := p.parts[i]
			var x [5]int
			raw, ok := twistRead(u[col], u[p.h+col])
			if ok {
				x, ok = p.v.part(int(raw[0]), int(raw[1]), part.weights[row])
			} else {
				s.bad++
			}
			if !ok {
				table := p.table[i]
				var packed int64
				for l := part.begin; l < part.end; l++ {
					packed += int64(a[l]) * table.lookup[p.code[j][l*p.h+col]]
				}
				x = table.restore(packed)
				recovered = false
				s.repairs++
				s.extra += int64(part.end - part.begin)
			}
			for d, y := range x {
				sum[d] += y
			}
		}
		if recovered {
			s.recovered++
		}
		for d, y := range sum {
			out[d*p.h+col] = float32(y)
		}
	}
}
