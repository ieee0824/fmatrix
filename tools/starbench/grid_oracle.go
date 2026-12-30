package main

import "unsafe"

// An oracle given the true axis labels, tables and the outer scales.
// It never runs detection. The full version applies the square
// tables densely on every line. The factored version implements the
// diagonal-plus-sum formula for a wide axis, and uses direct binary
// maps, except for the all-addition case. Access order and code are
// independent of the recovered Matrix and Flexible plans.
type knownGrid struct {
	gridTruth
	fast bool
}

func (v gridTruth) program(fast bool) plan {
	n := len(v.in)
	axes := make([]factorTable, len(v.axes))
	copy(axes, v.axes)
	v.axes = axes
	p := &knownGrid{gridTruth: v, fast: fast}
	size := uint64(unsafe.Sizeof(*p)) +
		uint64(cap(v.in)+cap(v.out))*uint64(unsafe.Sizeof(labelScale{})) +
		uint64(cap(v.axes))*uint64(unsafe.Sizeof(factorTable{}))
	mul, add, words := 2*n, 0, n
	for i, g := range v.axes {
		size += 8 * uint64(cap(g.a))
		w := g.width
		if !fast {
			words = 2 * n
			mul += w * n
			add += (w - 1) * n
			continue
		}
		if w == 2 {
			a := g.a
			switch {
			case a[1] != 1 || a[2] != 1:
				mul += 2 * n
				add += n
			case a[0] == 2 && a[3] == 2:
				add += 3 * (n / 2)
			default:
				mul += n
				add += n
			}
			continue
		}
		add += 2*n - n/w
		reduced := factorTable{width: w, a: make([]int64, w)}
		for j := range w {
			reduced.a[j] = g.a[j*w+j] - 1
			if reduced.a[j] != 1 {
				mul += n / w
			}
		}
		// The fast variant only needs the diagonal for a wide factor.
		size -= 8 * uint64(cap(g.a)-cap(reduced.a))
		v.axes[i] = reduced
	}
	return plan{fixedWork: true, mul: p.apply, words: words, bytes: size, mulCount: mul, addCount: add}
}

func (p *knownGrid) apply(y, x, work []int64, w int) {
	n := len(p.in)
	for j := range w {
		v, tmp := work[:n], work[n:]
		for i, r := range p.in {
			v[i] = r.scale * x[r.row*w+j]
		}
		s := 1
		for _, g := range p.axes {
			if p.fast {
				g.implicit(v, s)
			} else {
				g.table(tmp, v, s)
				tmp, v = v, tmp
			}
			s *= g.width
		}
		for i, r := range p.out {
			y[r.row*w+j] = r.scale * v[i]
		}
	}
}
func (g factorTable) table(y, x []int64, s int) {
	k := g.width
	for start := 0; start < len(x); start += k * s {
		for i := range k {
			row := g.a[i*k:][:k]
			for j := range s {
				v := row[0] * x[start+j]
				for h := 1; h < k; h++ {
					v += row[h] * x[start+j+s*h]
				}
				y[start+j+s*i] = v
			}
		}
	}
}
func (g factorTable) implicit(v []int64, s int) {
	k, a := g.width, g.a
	if k != 2 {
		for base := 0; base < len(v); base += k * s {
			r := v[base:][:k*s]
			for j := range s {
				t := r[j]
				for i := 1; i < k; i++ {
					t += r[j+i*s]
				}
				for i, d := range a {
					p := j + s*i
					if d == 1 {
						r[p] += t
					} else {
						r[p] = t + d*r[p]
					}
				}
			}
		}
		return
	}
	for base := 0; base < len(v); base += 2 * s {
		x, y := v[base:base+s], v[base+s:base+2*s]
		switch {
		case a[1] != 1 || a[2] != 1:
			for i, u := range x {
				t := y[i]
				x[i], y[i] = a[0]*u+a[1]*t, a[2]*u+a[3]*t
			}
		case a[0] == 2 && a[3] == 2:
			for i, u := range x {
				t := y[i]
				z := u + t
				x[i], y[i] = u+z, t+z
			}
		default:
			for i, u := range x {
				t := y[i]
				x[i], y[i] = a[0]*u+t, u+a[3]*t
			}
		}
	}
}
