package main

// This checker expands every physical interval result, even if Evaluate
// would never form its table. It uses exact tuple keys, not hash equality.
type classes struct {
	id, rep []int
}

type key struct{ a, b int64 }

func distinct(n int, f func(i int) key) classes {
	c := classes{id: make([]int, n)}
	dict := make(map[key]int, n)
	for i := range n {
		k := f(i)
		j, ok := dict[k]
		if !ok {
			j = len(c.rep)
			dict[k] = j
			c.rep = append(c.rep, i)
		}
		c.id[i] = j
	}
	return c
}

func join(a, b classes) classes {
	return distinct(len(a.id), func(i int) key { return key{int64(a.id[i]), int64(b.id[i])} })
}

// Refine the physical columns by each output row. The input partition
// bounds the final number of classes and allows an early exit.
func values(y matrix, input classes) classes {
	ids := make([]int, y.c)
	dict := make(map[key]int, y.c)
	for i := range y.r {
		clear(dict)
		for j := range y.c {
			k := key{int64(ids[j]), y.at(i, j)}
			v, ok := dict[k]
			if !ok {
				v = len(dict)
				dict[k] = v
			}
			ids[j] = v
		}
		if len(dict) == len(input.rep) {
			return input
		}
	}
	rep := make([]int, len(dict))
	for j, v := range ids {
		rep[v] = j
	}
	return classes{ids, rep}
}

type audit struct {
	merged, saved int // c<b and q<b, respectively
	keepC, keepQ  int // -1 when skipped; m+1 means impossible
}

type interval struct {
	left, raw, image classes
	y                matrix
	full, cut        [2]uint64 // raw then reclassified
}

// The minimum number of selected output rows that suffices for EVERY
// selection of that size. Two representatives are distinguishable if
// any one selected row separates them in at least one observation.
func protect(old int, raw classes, merged bool, observations ...matrix) int {
	m := observations[0].r
	if merged {
		return m + 1
	}
	if old >= m {
		return old
	}
	for i, x := range raw.rep {
		for _, y := range raw.rep[:i] {
			matches := 0
			for k := range m {
				if matches+(m-k) < old {
					break
				}
				equal := true
				for _, v := range observations {
					if v.at(k, x) != v.at(k, y) {
						equal = false
						break
					}
				}
				if equal {
					matches++
				}
			}
			old = max(old, matches+1)
			if old == m {
				return old
			}
		}
	}
	return old
}

func oracle(a, b matrix, probes bool) (interval, audit) {
	var z audit
	if !probes {
		z.keepC, z.keepQ = -1, -1
	}
	m, d, w := a.r, a.c, b.c
	var visit func(int, int) interval
	visit = func(lo, hi int) interval {
		leaf := hi-lo == 1
		var v, l, r interval
		var before classes
		charged := 0
		if leaf {
			v.left = distinct(m, func(i int) key { return key{a.at(i, lo), 0} })
			for _, i := range v.left.rep {
				if c := a.at(i, lo); c != 0 && c != 1 {
					charged++
				}
			}
			v.raw = distinct(w, func(j int) key { return key{b.at(lo, j), 0} })
			before = v.raw
			v.y = makeMatrix(m, w, func(i, j int) int64 { return a.at(i, lo) * b.at(lo, j) })
		} else {
			mid := (lo + hi) / 2
			l, r = visit(lo, mid), visit(mid, hi)
			v.left = join(l.left, r.left)
			charged = len(v.left.rep)
			v.raw, before = join(l.raw, r.raw), join(l.image, r.image)
			v.y = makeMatrix(m, w, func(i, j int) int64 { return l.y.at(i, j) + r.y.at(i, j) })
		}
		v.image = values(v.y, before)
		n, q := len(v.raw.rep), len(before.rep)
		if len(v.image.rep) < n {
			z.merged++
		}
		if q < n {
			z.saved++
		}
		if probes {
			z.keepC = protect(z.keepC, v.raw, len(v.image.rep) < n, v.y)
			if !leaf {
				z.keepQ = protect(z.keepQ, v.raw, q < n, l.y, r.y)
			}
		}

		// Count modes over physical columns. Charge each changed cell
		// once and each distinct non-default value once per left class.
		corrections := 0
		if lo != 0 || hi != d {
			freq := make(map[int64]int, w)
			for i := range m {
				clear(freq)
				high := 0
				for _, x := range v.y.v[i*w : (i+1)*w] {
					freq[x]++
					high = max(high, freq[x])
				}
				corrections += w - high
				if v.left.rep[v.left.id[i]] == i {
					corrections += len(freq) - 1
				}
			}
		}
		for j, cols := range [2]int{n, q} {
			v.full[j] = l.full[j] + r.full[j] + uint64(charged*cols)
			v.cut[j] = v.full[j] + uint64(corrections)
			if !leaf {
				v.cut[j] = min(v.cut[j], l.cut[j]+r.cut[j]+uint64(charged))
			}
		}
		return v
	}
	root := visit(0, d)
	return root, z
}

// A nonzero minor modulo this prime is nonzero over the integers.
// Report this lower bound as such, never as an unqualified rational rank.
func rank65521(a matrix) int {
	const prime = 65521
	v := make([]int64, len(a.v))
	for i, x := range a.v {
		v[i] = x % prime
	}
	r := 0
	for j := 0; j < a.c && r < a.r; j++ {
		i := r
		for i < a.r && v[i*a.c+j] == 0 {
			i++
		}
		if i == a.r {
			continue
		}
		for k := j; k < a.c; k++ {
			v[i*a.c+k], v[r*a.c+k] = v[r*a.c+k], v[i*a.c+k]
		}
		for i := r + 1; i < a.r; i++ {
			row := v[i*a.c : (i+1)*a.c]
			if f := row[j]; f != 0 {
				for k := j; k < a.c; k++ {
					row[k] = (row[k]*v[r*a.c+j] - f*v[r*a.c+k]) % prime
				}
			}
		}
		r++
	}
	return r
}
