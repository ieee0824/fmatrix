//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
)

func init() { tripleMethods = makeTriple }

type exchange struct{ low, high int }
type triplePlan struct {
	route    route
	swap     []exchange
	combined []float32
	temp     []float32
}

// The last third has no more significant neighbor. Give it rows
// whose support exceeds the lower two digits' limit. If an assignment
// exists this uses the fewest exchanges with the last third.
func rowOrder(weight []int, limit int, move bool) ([]exchange, bool) {
	if len(weight)%3 != 0 {
		panic("three row panels")
	}
	end := len(weight) * 2 / 3
	var swap []exchange
	next := end
	for i, n := range weight[:end] {
		if n <= limit {
			continue
		}
		if !move {
			return nil, false
		}
		for next < len(weight) && weight[next] > limit {
			next++
		}
		if next == len(weight) {
			return nil, false
		}
		swap = append(swap, exchange{i, next})
		next++
	}
	return swap, true
}

func (r *rowData) triple(move bool) *triplePlan {
	m := (r.m + 2) / 3
	weight := make([]int, 3*m)
	for i := range r.m {
		for _, v := range r.a[i*r.k:][:r.k] {
			if v != 0 {
				weight[i]++
			}
		}
		if weight[i] > 255 {
			return &triplePlan{}
		}
	}
	mode := direct
	swap, ok := rowOrder(weight, 127, move)
	if !ok {
		mode = checked
		swap, ok = rowOrder(weight, 191, move)
		if !ok {
			return &triplePlan{}
		}
	}
	rows := make([][]int8, 3*m)
	zero := make([]int8, r.k)
	for i := range rows {
		if i < r.m {
			rows[i] = r.a[i*r.k:][:r.k]
		} else {
			rows[i] = zero
		}
	}
	for _, s := range swap {
		rows[s.low], rows[s.high] = rows[s.high], rows[s.low]
	}
	p := &triplePlan{route: mode, swap: swap, combined: make([]float32, m*r.k), temp: make([]float32, r.n)}
	for i := range m {
		x, y, z := rows[i], rows[i+m], rows[i+2*m]
		for j := range r.k {
			p.combined[i*r.k+j] = float32(int32(x[j]) + (int32(y[j]) << 8) + (int32(z[j]) << 16))
		}
	}
	return p
}

// A rejected input or output uses the exact two-row product. A
// successful call restores the original order before exposing C.
func (p *triplePlan) run(r *rowData, w *rowWork, j int) (replaced bool) {
	if p.route == ordinary {
		r.product2(w.dst, w.pair, w.b[j])
		return false
	}
	m := (r.m + 2) / 3
	n := m * r.n
	l, b, h := w.dst[:n], w.dst[n:2*n], w.dst[2*n:3*n]
	single.SGEMM(h, p.combined, w.b[j], m, r.k, r.n, r.k)
	if p.route == direct {
		threeDirect(l, b, h)
	} else if threeChecked(l, b, h) {
		r.product2(w.dst, w.pair, w.b[j])
		return true
	}
	for _, s := range p.swap {
		u, v := w.dst[s.low*r.n:][:r.n], w.dst[s.high*r.n:][:r.n]
		copy(p.temp, u)
		copy(u, v)
		copy(v, p.temp)
	}
	return false
}

func (r *rowData) tripleWork() *rowWork {
	return r.work(max(3*((r.m+2)/3), 2*((r.m+1)/2)))
}

func makeTriple(r *rowData) []single.Method {
	w := r.tripleWork()
	fixed, reordered := r.triple(false), r.triple(true)
	return []single.Method{
		r.verify("dense", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, w.b[j], r.m, r.k, r.n, r.k)
		}),
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("fixed3", w.dst, func(j int) { fixed.run(r, w, j) }),
		r.verify("three", w.dst, func(j int) { reordered.run(r, w, j) }),
	}
}
