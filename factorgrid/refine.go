package factorgrid

// The first digit varies fastest. code maps physical positions to
// mixed-radix words. rep selects the first physical position of a word.
type coordinates struct {
	radix     []int
	code, rep []int
}

func (d *coordinates) index(size int) {
	if cap(d.rep) < size {
		d.rep = make([]int, size)
	} else {
		d.rep = d.rep[:size]
	}
	for i := len(d.code) - 1; i >= 0; i-- {
		d.rep[d.code[i]] = i
	}
}

// Label every word in a single pass per table. At each step the
// existing prefix of the table is copied b-1 times with one offset.
// The number of *new* entries over the entire loop is size-1.
type projection struct{ picked, other int }

func labels(widths []int, marked []bool, buf []projection) {
	buf[0] = projection{}
	n, a, b := 1, 1, 1
	for j, w := range widths {
		for x := 1; x < w; x++ {
			u, v := 0, 0
			if marked[j] {
				u = x * a
			} else {
				v = x * b
			}
			for t := range n {
				p := buf[t]
				buf[x*n+t] = projection{p.picked + u, p.other + v}
			}
		}
		if marked[j] {
			a *= w
		} else {
			b *= w
		}
		n *= w
	}
}

func keep(widths []int, marked []bool) ([]int, int) {
	left := make([]int, 1, len(widths)+1)
	p := 1
	for j, n := range widths {
		if !marked[j] {
			left = append(left, n)
			p *= n
		}
	}
	return left, p
}

func (d *coordinates) center(size int) {
	origin := d.code[0]
	if origin != 0 {
		for y, w := range d.code {
			pos := 1
			for _, b := range d.radix {
				z := origin / pos % b
				switch w / pos % b {
				case 0:
					w += z * pos
				case z:
					w -= z * pos
				}
				pos *= b
			}
			d.code[y] = w
		}
	}
	d.index(size)
}

// Only ordered sets of distinct values matter. Multiplicities in
// a cell may be arbitrary, including unequal numbers of copies.
type value struct {
	r          fraction
	next, rank int
}

func sameSet(a, b int, list []value) bool {
	for a >= 0 && b >= 0 {
		if list[a].r.cmp(list[b].r) != 0 {
			return false
		}
		a, b = list[a].next, list[b].next
	}
	return a == b
}

// Check every context. Once a digit is certified irrelevant, representatives
// with that digit zero suffice for all remaining tests. The surviving mass
// (number of entries, or total list lengths) then drops by a factor >= 2.
func responsible(widths []int, keys []int, different func(int, int) bool) []bool {
	for i := range keys {
		keys[i] = i
	}
	used := make([]bool, len(widths))
	step := 1
	for j, b := range widths {
		for _, x := range keys {
			y := x - (x/step%b)*step
			if y != x && different(x, y) {
				used[j] = true
				break
			}
		}
		if !used[j] {
			kept := keys[:0]
			for _, x := range keys {
				if x/step%b == 0 {
					kept = append(kept, x)
				}
			}
			keys = kept
		}
		step *= b
	}
	return used
}

// Form a provisional product. A row refining any cell changes just
// one genuine coordinate. Merge exactly those old digits on which
// its ordered sets depend and append the rank in each such set.
func (v view) refine(order []observation) coordinates {
	n, m := v.cols, 1
	d := coordinates{code: make([]int, n)}
	head, link, offset := make([]int, n), make([]int, n), make([]int, n)
	list := make([]value, 0, n)
	packed := make([]projection, n)
	var sorter buckets
	for _, row := range order {
		if m == n {
			break
		}
		list = sorter.sets(v, row.row, d.code, head[:m], link, list)
		if len(list) == m {
			continue
		}
		active := responsible(d.radix, offset[:m], func(x, y int) bool { return !sameSet(head[x], head[y], list) })
		widths, p := keep(d.radix, active)
		labels(d.radix, active, packed)
		widths[0] = len(list) / p
		next := 0
		for cell := range m {
			a, b := packed[cell].picked, packed[cell].other
			rank := 0
			for e := head[cell]; e >= 0; e = list[e].next {
				list[e].rank = rank
				rank++
			}
			if b == 0 {
				offset[a] = next
				next += rank
			}
		}
		if next != widths[0] {
			panic("inconsistent refinement")
		}
		for y, w := range d.code {
			a, b := packed[w].picked, packed[w].other
			d.code[y] = offset[a] + list[link[y]].rank + widths[0]*b
		}
		m = len(list)
		d.radix = widths
	}
	d.center(m)
	return d
}

func (d *coordinates) merge(marked []bool, packed []projection) {
	labels(d.radix, marked, packed)
	next, p := keep(d.radix, marked)
	next[0] = len(d.rep) / p
	if len(next) >= len(d.radix) {
		panic("failed row must link at least two digits")
	}
	for y, w := range d.code {
		left, right := packed[w].picked, packed[w].other
		d.code[y] = left + next[0]*right
	}
	d.radix = next
	d.index(len(d.rep))
}

// For each non-singleton word store one equation linking it to the
// word with its first nonzero digit reset and that isolated digit.
type check struct{ word, parent, single int }

func (d coordinates) equations(buf []check) []check {
	step := 1
	buf = buf[:0]
	for _, b := range d.radix {
		for p := step * b; p < len(d.rep); p += step * b {
			for x := step; x < step*b; x += step {
				buf = append(buf, check{d.rep[p+x], d.rep[p], d.rep[x]})
			}
		}
		step *= b
	}
	return buf
}

// A later row need not refine any cell. Its numerical values may
// still require two or more provisional digits to stay together.
func (v view) coordinates() coordinates {
	order := v.order()
	d := v.refine(order)
	if len(d.radix) < 2 {
		return d
	}
	tests := d.equations(make([]check, 0, len(d.rep)))
	var scratch []int
	var p []projection
	for _, row := range order {
		i := row.row
		zero := v.ratio(i, 0)
		for _, z := range tests {
			if compare(v.ratio(i, z.word), zero, v.ratio(i, z.parent), v.ratio(i, z.single)) == 0 {
				continue
			}
			if p == nil {
				p = make([]projection, len(d.rep))
				scratch = make([]int, len(d.rep))
			}
			d.merge(responsible(d.radix, scratch, func(x, y int) bool {
				return v.ratio(i, d.rep[x]).cmp(v.ratio(i, d.rep[y])) != 0
			}), p)
			if len(d.radix) == 1 {
				return d
			}
			tests = d.equations(tests)
			break
		}
	}
	return d
}
