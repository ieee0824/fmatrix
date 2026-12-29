package main

import "math/bits"

// Build a supplied-label tensor control for the middle layer at
// base two. One marker selects the first physical entry, the sign
// selects the last. Walk both sides in descending physical order.
func (s layerSpec) trim(v knownLayer) plan {
	if s.base != 2 || s.k != 2*s.r || s.k > 14 {
		panic("unsupported trim")
	}
	words := 1 << s.k
	m := s.size()
	n := m - s.extra
	masks := s.masks()
	encode := func(src []labelScale) []labelScale {
		first, last := make([]int, n), make([]int, n)
		for i, u := range src {
			last[labelRank(u.row)] = i
		}
		for i := len(src) - 1; i >= 0; i-- {
			first[labelRank(src[i].row)] = i
		}
		out := make([]labelScale, m)
		for i, u := range src {
			j := labelRank(u.row)
			code := int(masks[j][0])
			if i == first[j] {
				code |= words
			}
			if i != last[j] {
				code = ^code
			}
			out[i] = labelScale{code, u.scale}
		}
		return out
	}
	v = knownLayer{encode(v.rows), encode(v.cols)}
	k, r := s.k, s.r
	return plan{fixedWork: true, words: words, bytes: v.storage(),
		mulCount: 2 * m, addCount: s.extra + (k+2)*words - 2*(k+1)*n,
		mul: func(y, x, w []int64, width int) {
			for col := range width {
				for i := m - 1; i >= 0; i-- {
					b := v.cols[i]
					c := labelRank(b.row)
					j := c & (words - 1)
					z := b.scale * x[i*width+col]
					if b.row < 0 {
						z += w[j]
					}
					w[j] = z
					if c >= words {
						if j&1 == 0 {
							z += z
						}
						w[j^1] = z
					}
				}
				trimCenter(w, k, r)
				hi := words / 2
				for i := m - 1; i >= 0; i-- {
					b := v.rows[i]
					c := labelRank(b.row)
					j := c & (words - 1)
					var z int64
					if b.row < 0 {
						z = w[j]
					} else {
						base := j &^ hi
						a := w[base]
						z = a + w[base+hi]
						if j&hi != 0 {
							z += a
						}
						if c < words {
							w[j] = z
						}
					}
					y[i*width+col] = b.scale * z
				}
			}
		}}
}

// Before the midpoint all output prefixes fit. Skip impossible
// inputs once per high suffix. After it, both inputs are available,
// and each low prefix determines which outputs can still be used.
func trimCenter(w []int64, k, r int) {
	for t := 1; t < r; t++ {
		step := 1 << t
		for i := 0; i < len(w); i += 2 * step {
			d := r - bits.OnesCount(uint(i))
			if d < 0 || d > t+1 {
				continue
			}
			a, b := w[i:i+step], w[i+step:i+2*step]
			switch d {
			case 0:
				for j, u := range a {
					b[j] = u + u
				}
			case t + 1:
				copy(a, b)
			default:
				for j, u := range a {
					v := u + b[j]
					a[j], b[j] = v, v+u
				}
			}
		}
	}
	for t := r; t < k-1; t++ {
		step := 1 << t
		for i := 0; i < step; i++ {
			d := r - bits.OnesCount(uint(i))
			if d < 0 || d > k-t {
				continue
			}
			switch d {
			case 0:
				for j := i; j < len(w); j += 2 * step {
					w[j] += w[j+step]
				}
			case k - t:
				for j := i; j < len(w); j += 2 * step {
					a := w[j]
					w[j+step] += a + a
				}
			default:
				for j := i; j < len(w); j += 2 * step {
					a := w[j]
					v := a + w[j+step]
					w[j], w[j+step] = v, v+a
				}
			}
		}
	}
}
