package main

import "slices"

// A pathStep restores dst += src, or dst -= ^src when src is
// negative. The complement encoding also represents a negative zero
// index. The indices always refer to physical rows or columns.
type pathStep struct {
	dst, src int32
}

func (s pathStep) source() int32 {
	if s.src < 0 {
		return ^s.src
	}
	return s.src
}

func (s pathStep) transpose() pathStep {
	if s.src < 0 {
		return pathStep{^s.src, ^s.dst}
	}
	return pathStep{s.src, s.dst}
}

type pathAxis struct {
	a           []int64
	size, width int
	step, cross int
}

func (v pathAxis) at(i, j int) int64 { return v.a[i*v.step+j*v.cross] }

func pathMagnitude(x int64) uint64 {
	if x < 0 {
		return -uint64(x)
	}
	return uint64(x)
}

// Majority preferences may contain cycles. Use a fixed merge schedule
// whose result is always a permutation, even for an inconsistent vote.
func (v pathAxis) before(i, j int) bool {
	a, b := 0, 0
	for t := range v.width {
		x, y := pathMagnitude(v.at(i, t)), pathMagnitude(v.at(j, t))
		if x < y {
			a++
			if a > v.width/2 {
				return true
			}
		} else if y < x {
			b++
			if b > v.width/2 {
				return false
			}
		}
	}
	return i < j
}

func pathIdentity(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return p
}

func (v pathAxis) order() []int {
	order, tmp := pathIdentity(v.size), make([]int, v.size)
	for w := 1; w < v.size; w *= 2 {
		for l := 0; l < v.size; l += 2 * w {
			t, r := min(l+w, v.size), min(l+2*w, v.size)
			i, j := l, t
			for h := l; h < r; h++ {
				if i == t || (j < r && v.before(order[j], order[i])) {
					tmp[h] = order[j]
					j++
				} else {
					tmp[h] = order[i]
					i++
				}
			}
		}
		order, tmp = tmp, order
	}
	return order
}

// Compare each column with physical column zero. Unknown or zero
// signs count against a strict majority. A common global sign cancels.
func pathSigns(a []int64, m, k int) ([]bool, []bool) {
	rows, cols := make([]bool, m), make([]bool, k)
	for j := 1; j < k; j++ {
		votes := 0
		for i := range m {
			u, v := a[i*k], a[i*k+j]
			if u != 0 && v != 0 && (u < 0) != (v < 0) {
				votes++
			}
		}
		cols[j] = votes > m/2
	}
	for i := range m {
		votes := 0
		for j, neg := range cols {
			x := a[i*k+j]
			if x != 0 && (x < 0) != neg {
				votes++
			}
		}
		rows[i] = votes > k/2
	}
	return rows, cols
}

// Test only neighboring positions in the inferred order. Two positions
// stay in the same run if strictly more than half of the *increments*
// across the other axis agree. This uses no fitted slope or labels.
func (v pathAxis) breaks(order, other []int, flips, across []bool) []bool {
	head := make([]bool, v.size)
	head[0] = true
	for h := 1; h < v.size; h++ {
		i, j := order[h], order[h-1]
		var prev int64
		agree := 0
		for t, u := range other {
			a, b := v.at(i, u), v.at(j, u)
			if flips[i] != across[u] {
				a = -a
			}
			if flips[j] != across[u] {
				b = -b
			}
			if t != 0 && a-b == prev {
				agree++
			}
			prev = a - b
		}
		head[h] = agree <= (v.width-1)/2
	}
	return head
}

// Inverse of a first or second difference on the run heads,
// followed by a first prefix sum within each run. Nil head gives
// the ordinary transform with one head per position.
func pathChain(order []int, flips, head []bool, degree int) []pathStep {
	heads := make([]int, 0, len(order))
	var tail []pathStep
	link := func(i, j int) pathStep {
		s := pathStep{int32(i), int32(j)}
		if flips != nil && flips[i] != flips[j] {
			s.src = ^s.src
		}
		return s
	}
	for h, i := range order {
		if head == nil || head[h] {
			heads = append(heads, i)
		} else {
			tail = append(tail, link(i, order[h-1]))
		}
	}
	count := len(order) - 1
	if degree == 2 {
		count += max(0, len(heads)-2)
	}
	steps := make([]pathStep, 0, count)
	for pass := degree; pass > 0; pass-- {
		for j := pass; j < len(heads); j++ {
			steps = append(steps, link(heads[j], heads[j-1]))
		}
	}
	return append(steps, tail...)
}

func (v pathAxis) options(order, other []int, flips, across []bool) [][]pathStep {
	p := [][]pathStep{nil}
	add := func(t []pathStep) {
		for _, u := range p {
			if slices.Equal(u, t) {
				return
			}
		}
		p = append(p, t)
	}
	raw := pathIdentity(v.size)
	head := v.breaks(order, other, flips, across)
	for degree := 1; degree <= 2; degree++ {
		add(pathChain(raw, nil, nil, degree))
		add(pathChain(order, flips, nil, degree))
		add(pathChain(order, flips, head, degree))
	}
	return p
}

// R is represented by the operations for R^{-1}. Apply their
// inverses in the opposite order while preparing the residual.
func pathDifference(x []int64, steps []pathStep) {
	for j := len(steps) - 1; j >= 0; j-- {
		s := steps[j]
		if s.src < 0 {
			x[s.dst] += x[^s.src]
		} else {
			x[s.dst] -= x[s.src]
		}
	}
}

func pathRows(a []int64, k int, steps []pathStep) {
	for j := len(steps) - 1; j >= 0; j-- {
		s := steps[j]
		dst := a[int(s.dst)*k:][:k]
		src := a[int(s.source())*k:][:k]
		if s.src < 0 {
			for h, x := range src {
				dst[h] += x
			}
		} else {
			for h, x := range src {
				dst[h] -= x
			}
		}
	}
}

// Score exact supports, not the fraction of favorable votes. Try the
// identity first. All ties keep the earlier candidate. One full dense
// scratch matrix suffices even when the two axis lengths are unequal.
func pathSelect(a []int64, m, k int) ([]pathStep, []pathStep, []int64) {
	left, right := pathAxis{a, m, k, k, 1}, pathAxis{a, k, m, 1, k}
	idx, jdx := left.order(), right.order()
	neg, flip := pathSigns(a, m, k)
	rows := left.options(idx, jdx, neg, flip)
	cols := right.options(jdx, idx, flip, neg)
	buf := make([]int64, len(a))
	line := make([]int64, k)
	var row, col []pathStep
	best := 2*len(a) + 1
	for _, r := range rows {
		if len(r) >= best {
			continue
		}
		copy(buf, a)
		pathRows(buf, k, r)
		for _, c := range cols {
			score := len(r) + len(c)
			if score >= best {
				continue
			}
			for i := range m {
				copy(line, buf[i*k:][:k])
				pathDifference(line, c)
				for _, v := range line {
					if v != 0 {
						score += 2
					}
				}
				if score >= best {
					break
				}
			}
			if score < best {
				row, col, best = r, c, score
			}
		}
	}
	copy(buf, a)
	pathRows(buf, k, row)
	for i := range m {
		pathDifference(buf[i*k:][:k], col)
	}
	return row, col, buf
}

const pathLimit = min(1<<28, int(^uint(0)>>1)/128)

// compilePath borrows only the physical row-major coefficients. No
// dimensions, labels or signs other than the two matrix sizes are known.
func compilePath(a []int64, m, k int) *pathPlan {
	if m < 1 || k < 1 || m > pathLimit/k || len(a) != m*k {
		return nil
	}
	row, col, data := pathSelect(a, m, k)
	p := &pathPlan{m: m, k: k, row: row}
	if len(row)+len(col) != 0 {
		p.patch = pathExtract(data, m, k, row, col)
	}
	// The RHS needs the transpose of the inverse. Reverse the
	// sequence and transpose each individual update.
	p.column = make([]pathStep, len(col))
	for j, e := range col {
		p.column[len(col)-1-j] = e.transpose()
	}
	terms := 0
	for _, v := range data {
		if v != 0 {
			terms++
		}
	}
	if terms == len(a) {
		p.value = data // fully dense, no indirect addressing necessary
		return p
	}
	p.end = make([]int32, m)
	p.index = make([]int32, terms)
	p.value = make([]int64, terms)
	pos := 0
	for i := range m {
		for j, v := range data[i*k:][:k] {
			if v != 0 {
				p.index[pos], p.value[pos] = int32(j), v
				pos++
			}
		}
		p.end[i] = int32(pos)
	}
	return p
}
