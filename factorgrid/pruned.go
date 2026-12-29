package factorgrid

// For top weight q>=2 each group contains inputs with one maximum
// label. The first group is a single input with q broadcasts. All
// later groups finish with the only ordinary run into the beginning
// of layer q-1, so no extra group descriptors need to be retained.
func (f inclusion) boundaries(ends []int) {
	q := len(f.offset) - 1
	ends[0] = q
	i := 1
	for j := q; j < len(f.runs); j++ {
		v := f.runs[j]
		if v.src >= 0 && v.dst == f.offset[q-1] {
			ends[i] = j + 1
			i++
		}
	}
}

func (f inclusion) block(lo, hi int) (int, int) {
	if lo == 0 {
		return 0, 1
	}
	z := f.runs[hi-1]
	return z.src, z.n
}

// lowDown produces every subset sum except weight q-1. A group
// still needs its children's partial sums on that layer. Only the
// last run in the group can be omitted.
func (f inclusion) lowDown(x []int64, ends []int) {
	lo := 0
	for _, hi := range ends {
		inclusion{runs: f.runs[lo : hi-1]}.down(x)
		lo = hi
	}
}

// In reverse there is no independent weight q-1 value to add to.
// Initialize the last child contribution by a copy, not by +=.
func (f inclusion) lowReverse(x []int64, lo, hi int) {
	hi--
	if lo > 0 {
		hi--
		v := f.runs[hi]
		copy(x[v.src:v.src+v.n], x[v.dst:v.dst+v.n])
	}
	inclusion{runs: f.runs[lo:hi]}.up(x)
}

// The transform of S=X+Y needs every weight. In the transform of
// Y, the next-to-top weight dies after lowDown. Its storage holds a
// whole group of X while the corresponding S values are consumed.
func (f inclusion) prunedDown(x, y []int64, ends []int) {
	q := len(f.offset) - 1
	free := y[f.offset[q-1]:f.offset[q-2]]
	f.lowDown(y, ends)
	lo := 0
	for _, hi := range ends {
		start, n := f.block(lo, hi)
		u, v := x[start:start+n], y[start:start+n]
		saved := free[:n]
		copy(saved, u)
		for i, z := range v {
			u[i] += z
		}
		inclusion{runs: f.runs[lo:hi]}.down(x)
		for i, z := range saved {
			d := z - v[i]
			u[i], v[i] = d-v[i], -3*d
		}
		lo = hi
	}
}

func (p *Johnson) prunedPairs(work []int64) {
	f := p.f
	x, y := work[:f.size], work[f.size:]
	q := p.r - 1
	// Even C(34,17)^2 entries cannot fit in an addressable int64
	// array, so r<=16 on both 32- and 64-bit Go targets.
	var buf [17]int
	ends := buf[:p.r+1]
	f.boundaries(ends)
	f.prunedDown(x, y, ends)
	n := p.n / 2
	for i := n; i < f.offset[q-2]; i++ {
		x[i] *= -2
	}
	end := f.size
	for j, start := range f.offset[:q-1] {
		a, b := x[start:end], y[start:end]
		t := q - j
		if t == 2 {
			for i, z := range a {
				d := z - b[i]
				v := b[i] - d
				a[i], b[i] = 2*(d-v), 6*v
			}
		} else {
			d := int64(1) << t
			if t&1 != 0 {
				d = -d
			}
			g := d + 2
			twice := 2 * g
			for i, z := range a {
				v := b[i]
				a[i], b[i] = d*z-g*v, twice*v-g*z
			}
		}
		end = start
	}
	f.up(x)
	for i := len(ends) - 1; i > 0; i-- {
		f.lowReverse(y, ends[i-1], ends[i])
	}
	f.lowReverse(y, 0, ends[0])
	for i, v := range x[:n] {
		y[i] += v
	}
}
