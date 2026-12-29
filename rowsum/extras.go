package rowsum

import "math/bits"

// An output sum needs a gate of its own. Search only for the other
// sums needed to make every gate constructible. An obligation is a
// pair of missing, non-singleton children. A zero mask is a free child.
type obligation struct{ a, b uint64 }
type library struct {
	list []uint64
	have map[uint64]bool
	left *int64
}

func (lib *library) missing(x uint64) uint64 {
	if x&(x-1) == 0 || lib.have[x] {
		return 0
	}
	return x
}

// For each unavailable split add at most two missing children. Branch
// on the shortest list of alternatives. A split into two available
// masks satisfies the target forever; no commitments are needed.
func (lib *library) branch(extra int) (found, complete bool) {
	var best []obligation
	for _, x := range lib.list {
		ok := false
		var options []obligation
		for a := (x - 1) & x; a > x/2; a = (a - 1) & x {
			if *lib.left <= 0 {
				return false, false
			}
			*lib.left--
			u, v := lib.missing(a), lib.missing(x^a)
			if u == 0 && v == 0 {
				ok = true
				break
			}
			if u == 0 {
				u, v = v, 0
			}
			if extra > 1 || extra == 1 && v == 0 {
				if best == nil || len(options) < len(best) {
					options = append(options, obligation{u, v})
				}
			}
		}
		if ok {
			continue
		}
		if len(options) == 0 {
			return false, true
		}
		if best == nil || len(options) < len(best) {
			best = options
		}
	}
	if best == nil {
		return true, true
	}
	for _, p := range best {
		n := len(lib.list)
		lib.list = append(lib.list, p.a)
		lib.have[p.a] = true
		if p.b != 0 {
			lib.list = append(lib.list, p.b)
			lib.have[p.b] = true
		}
		found, complete := lib.branch(extra - (len(lib.list) - n))
		if found {
			return true, true
		}
		for _, x := range lib.list[n:] {
			delete(lib.have, x)
		}
		lib.list = lib.list[:n]
		if !complete {
			return false, false
		}
	}
	return false, true
}

func (lib *library) program(rows []uint64, k int) circuit {
	c := start(len(rows), k)
	ids := make(map[uint64]id)
	var build func(uint64) id
	build = func(x uint64) id {
		if x == 0 {
			return 0
		}
		if x&(x-1) == 0 {
			return id(bits.TrailingZeros64(x) + 1)
		}
		if v := ids[x]; v != 0 {
			return v
		}
		for a := (x - 1) & x; a > x/2; a = (a - 1) & x {
			if lib.missing(a) == 0 && lib.missing(a^x) == 0 {
				v := c.add(build(a), build(a^x))
				ids[x] = v
				return v
			}
		}
		panic("rowsum: missing decomposition in a feasible library")
	}
	for i, x := range rows {
		c.out[i] = build(x)
	}
	c.lower = len(c.sums)
	return c
}

// The minimum is searched in the interval proved by the previous
// algorithms. A completed failure raises the lower bound by one, even
// if the next attempt times out. No certificate comes from a timeout.
func extras(a relation, base circuit, rev bool, left *int64) circuit {
	m, k := a.rows, a.cols
	shift := 0
	if rev {
		m, k = k, m
		shift = a.rows - a.cols
	}
	if k > 64 || *left <= 0 {
		return base
	}
	rows := make([]uint64, m)
	for _, e := range a.edges {
		y, x := e.row, e.col
		if rev {
			y, x = x, y
		}
		rows[y] |= 1 << x
	}
	lib := library{have: make(map[uint64]bool), left: left}
	for _, x := range rows {
		if lib.missing(x) != 0 {
			lib.list = append(lib.list, x)
			lib.have[x] = true
		}
	}
	base.lower = max(base.lower, len(lib.list)-shift)
	for base.lower < len(base.sums) {
		ok, done := lib.branch(base.lower + shift - len(lib.list))
		if !done {
			return base
		}
		if !ok {
			base.lower++
			continue
		}
		c := lib.program(rows, k)
		if rev {
			c = c.transpose()
		}
		if len(c.sums) != base.lower {
			panic("rowsum: inconsistent library certificate")
		}
		return c
	}
	return base
}
