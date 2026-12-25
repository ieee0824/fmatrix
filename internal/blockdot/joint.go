//go:build armprobe || chainbench

package blockdot

import "math"

// Joint4 holds windows, repeated values and exceptions simultaneously.
// One header per row segment and no workspace for the multiplication.
type Joint4 struct {
	m, k    int
	headers []uint32
	spans   []uint32 // last flag, count of quads, and position
	quads   []uint32
	col     []uint16 // common indices followed by exception indices
	val     []int8   // only the exceptions
}

func (q *Joint4) Bytes() int {
	return 4*(len(q.headers)+len(q.spans)+len(q.quads)) + 2*len(q.col) + len(q.val)
}
func (q *Joint4) WorkLen4() int { return 0 }

type jointSize struct {
	spans, quads, indices, explicit int
}

func (j jointSize) bytes() int64 {
	return 4*(int64(j.spans)+int64(j.quads)) + 2*int64(j.indices) + int64(j.explicit)
}

func (s *jointScratch) count(row []int8, common int8, w *jointSize) {
	for i := 0; i < len(s.pos); {
		end := i + int(s.use[i])
		x := int(s.pos[i])
		if i == end {
			w.indices++
			if row[x] != common {
				w.explicit++
			}
		} else {
			w.spans++
			w.quads += 1 + (int(s.pos[end])-x)/4
		}
		i = end + 1
	}
}

// The second pass knows all final storage sizes. Fill common indices
// from the start of the sublist and use the remaining space for the
// exceptions. Intersecting windows leave earlier coefficients zeroed.
func (q *Joint4) emit(s *jointScratch, row []int8, common int8, start, end jointSize) uint32 {
	n := end.indices - start.indices
	e := end.explicit - start.explicit
	c := n - e
	a, b := start.indices, start.indices+c
	l, u, w := start.spans, start.quads, start.explicit
	for i := 0; i < len(s.pos); {
		last := i + int(s.use[i])
		x := int(s.pos[i])
		if last != i {
			quads := 1 + (int(s.pos[last])-x)/4
			base := min(x, len(row)-4*quads)
			q.spans[l] = uint32(quads)<<16 | uint32(base)
			l++
			for _, p := range s.pos[i : last+1] {
				t := int(p) - base
				q.quads[u+t/4] |= uint32(uint8(row[p])) << (8 * (t & 3))
			}
			u += quads
		} else if row[x] == common {
			q.col[a] = uint16(x)
			a++
		} else {
			q.col[b], q.val[w] = uint16(x), row[x]
			b++
			w++
		}
		i = last + 1
	}
	if l != start.spans {
		q.spans[l-1] |= jointWindows
	}
	if c > 256 {
		jointFold(q.col[start.indices:a], common)
	}
	return jointCode(c, e, common, l != start.spans)
}

func PackJoint4(src []int8, m, k int, rule JointRule) (*Joint4, error) {
	if !panelShape(m, k) || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 || rule > JointExact {
		return nil, ErrShape
	}
	g := 1 + (k-1)/csrWidth
	if m > (math.MaxInt/4)/g {
		return nil, ErrShape
	}
	q := &Joint4{m: m, k: k, headers: make([]uint32, m*g)}
	n := min(k, csrWidth)
	buf := make([]uint16, 2*n)
	s := jointScratch{buf[:0:n], buf[n:]}
	var w jointSize
	for pass := range 2 {
		if pass == 1 {
			if w.bytes() > int64(math.MaxInt-4*len(q.headers)) {
				return nil, ErrShape
			}
			q.spans, q.quads = make([]uint32, w.spans), make([]uint32, w.quads)
			q.col, q.val = make([]uint16, w.indices), make([]int8, w.explicit)
			w = jointSize{}
		}
		for i := range m {
			r := src[i*k : (i+1)*k]
			for h := range g {
				row := r[h*csrWidth : min(k, (h+1)*csrWidth)]
				slot := i*g + h
				s.load(row)
				before := w
				if pass == 0 {
					win := s.choose(row, rule)
					s.count(row, win.common, &w)
					if w.bytes()-before.bytes() != int64(win.cost) || win.cost > 65545 {
						panic("blockdot: inconsistent joint cost")
					}
					q.headers[slot] = uint32(uint8(win.price))<<8 | uint32(uint8(win.common))
				} else {
					tag := q.headers[slot]
					jointDP(row, s.pos, s.use, int8(tag>>8), nil)
					s.count(row, int8(tag), &w)
					q.headers[slot] = q.emit(&s, row, int8(tag), before, w)
				}
			}
		}
	}
	return q, nil
}

func (q *Joint4) valid(dst []int32, b []int8) bool {
	return q != nil && q.k > 0 && q.m > 0 && len(dst) == 4*q.m && len(b) == 4*q.k
}

// MulGo4 evaluates a plan directly on row-major B. A tagged long
// list uses a close pair of positions to supply its multiplier.
func (q *Joint4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !q.valid(dst, b) {
		return ErrShape
	}
	g := len(q.headers) / q.m
	l, u, a, w := 0, 0, 0, 0
	for i := range q.m {
		var sum [4]int32
		for h, tag := range q.headers[i*g : (i+1)*g] {
			rhs := b[4*h*csrWidth : 4*min(q.k, (h+1)*csrWidth)]
			if tag&jointWindows != 0 {
				for {
					p := q.spans[l]
					l++
					pos := 4 * int(uint16(p))
					for range (p &^ jointWindows) >> 16 {
						v := q.quads[u]
						u++
						for range 4 {
							flexAdd(&sum, int8(v), rhs[pos:pos+4])
							pos += 4
							v >>= 8
						}
					}
					if p&jointWindows != 0 {
						break
					}
				}
			}
			c, e, v := jointParse(tag)
			if c > 0 {
				var group [4]int32
				if c > 256 {
					x, y, value := jointUnfold(q.col[a], q.col[a+1])
					v = value
					flexAdd(&group, 1, rhs[int(x)*4:])
					flexAdd(&group, 1, rhs[int(y)*4:])
					a, c = a+2, c-2
				}
				for _, p := range q.col[a : a+c] {
					flexAdd(&group, 1, rhs[int(p)*4:])
				}
				for j, t := range group {
					sum[j] += int32(v) * t
				}
				a += c
			}
			for _, p := range q.col[a : a+e] {
				flexAdd(&sum, q.val[w], rhs[int(p)*4:])
				w++
			}
			a += e
		}
		copy(dst[i*4:i*4+4], sum[:])
	}
	return nil
}
