package factorgrid

// The price of a cut with two small children is exact. If a child
// has width at least b, its outer endpoint does not affect the price.
// Among such prices we can minimize any nonnegative linear combination.
type bandWeights struct{ low, high int64 }

type bandCell struct{ value, cut int }

type bandLocal struct {
	d, b, stride int
	cells        []bandCell
}

func newBandLocal(d, b int) bandLocal {
	stride := min(d, 2*b-2)
	return bandLocal{d, b, stride, make([]bandCell, d*stride)}
}

// Index [l,h), with h-l <= 2b-2. Singletons have value zero.
func (a bandLocal) cell(l, h int) *bandCell {
	return &a.cells[l*a.stride+h-l-1]
}

// Increasing h, decreasing l. Both children are strictly shorter
// than b. Intervals of length >= b are seeds, not arbitrary optima.
func (a bandLocal) put(l, k, h, g int) {
	p := a.cell(l, h)
	v := a.cell(l, k).value + a.cell(k, h).value + g
	if p.cut == 0 || v < p.value {
		*p = bandCell{v, k}
	}
}

type bandTrace struct {
	value       int64
	start, prev int
}

// Scan a sequence of groups. Each group consists of a seed, small
// pieces on its left and small pieces on its right. State 0 is before
// the seed and state 1 is after it. A transition from 1 to 0 consumes
// no leaves and pays for the boundary between successive groups.
func (a bandLocal) best(w bandWeights, price func(l, k, h int) (int, int)) (int64, []int) {
	d, b := a.d, a.b
	const inf = int64(1) << 62
	path := [2][]bandTrace{make([]bandTrace, d+1), make([]bandTrace, d+1)}
	for _, row := range path {
		for j := range row {
			row[j].value = inf
		}
	}
	path[0][0].value = 0
	step := func(i, from, j, to int, extra int64) {
		p := &path[to][j]
		if v := path[from][i].value + extra; v < p.value {
			*p = bandTrace{v, i, from}
		}
	}
	outside := func(l, k, h int) int64 {
		low, high := price(l, k, h)
		return int64(low)*w.low + int64(high)*w.high
	}
	for i := 0; i < d; i++ {
		if i >= b && d-i >= b {
			step(i, 1, i, 0, outside(0, i, d))
		}
		for j := i + 1; j <= min(d, i+2*b-2); j++ {
			u := int64(a.cell(i, j).value) * (w.low + w.high)
			if j-i >= b {
				step(i, 0, j, 1, u)
			} else {
				if d-j >= b {
					step(i, 0, j, 0, u+outside(i, j, d))
				}
				if i >= b {
					step(i, 1, j, 1, u+outside(0, i, j))
				}
			}
		}
	}
	if path[1][d].value == inf {
		panic("no band path")
	}
	return path[1][d].value, a.restore(path)
}

// Emit split priorities bottom up. Imposing a total order on independent
// splits is harmless and keeps every priority between 2-d and 0.
func (a bandLocal) restore(path [2][]bandTrace) []int {
	type piece struct{ l, h int }
	result := make([]int, a.d)
	next := 2 - a.d
	push := func(k int) { result[k] = next; next++ }
	var local func(piece)
	local = func(t piece) {
		if t.h <= t.l+1 {
			return
		}
		k := a.cell(t.l, t.h).cut
		local(piece{t.l, k})
		local(piece{k, t.h})
		push(k)
	}
	var left, right []piece
	var seed piece
	finish := func() {
		local(seed)
		// Traceback encounters left pieces inside out, right pieces
		// outside in. Attach the nearer pieces before the farther ones.
		for i, j := 0, len(right); i < len(left) || j > 0; {
			if j == 0 || i < len(left) && left[i].h-left[i].l <= right[j-1].h-right[j-1].l {
				local(left[i])
				push(left[i].h)
				i++
			} else {
				j--
				local(right[j])
				push(right[j].l)
			}
		}
		left, right = left[:0], right[:0]
	}
	var cuts []int
	for j, state := a.d, 1; j > 0; {
		step := path[state][j]
		t := piece{step.start, j}
		switch {
		case step.prev == 1 && state == 0:
			finish()
			cuts = append(cuts, j)
		case step.prev == 0 && state == 1:
			seed = t
		case state == 0:
			left = append(left, t)
		default:
			right = append(right, t)
		}
		j, state = step.start, step.prev
	}
	finish()
	// Group boundaries are in descending order. Keep their tree balanced.
	var join func([]int)
	join = func(c []int) {
		if len(c) == 0 {
			return
		}
		k := len(c) / 2
		join(c[:k])
		join(c[k+1:])
		push(c[k])
	}
	join(cuts)
	if next != 1 {
		panic("incomplete band tree")
	}
	return result
}
