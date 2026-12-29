package mixedrank

import "unsafe"

// Stats describes one right column. Rank and Bounds always refer to
// the prime field. Multiplies and Additions are the formal arithmetic
// counts for the actual factors, including any integer fallbacks.
type Stats struct {
	Bundles, Nonzero, Rank, RankLower       int
	Multiplies, Additions, ContributingRows int
	// Lower is a bound for the pivot multiplication cost over the
	// field. It uses independent pairs and nonzero local vectors.
	Lower int
	// Fallbacks counts bundles stored without compression because
	// the lifted coordinates did not reconstruct the integer input.
	Fallbacks int
}

func (s Stats) OptimalRank() bool      { return s.Rank == s.RankLower }
func (s Stats) OptimalFieldCost() bool { return s.Fallbacks == 0 && s.Multiplies == s.Lower }

// program stores a pivot interpolation C[I B] or its transpose.
// In a job the chosen vectors come first. C is stored by column;
// B is stored one column per remaining vector.
type job struct {
	base, dim, d, r, indices, coeff int
	row                             bool
	fresh                           bool
}
type value interface{ uint16 | int64 }
type program[T value] struct {
	shape   Shape
	jobs    []job
	indices []int
	coeff   []T
	peak    int
	full    bool
}
type Matrix struct{ program[uint16] }
type Integer struct{ program[int64] }

func (p *program[T]) RetainedBytes() uint64 {
	var x T
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.jobs))*uint64(unsafe.Sizeof(job{})) +
		uint64(cap(p.indices))*uint64(unsafe.Sizeof(int(0))) + uint64(cap(p.coeff))*uint64(unsafe.Sizeof(x))
}

// In an assigned bundle, r >= s where s is the number of its
// selected vectors. If r>0 then
// r(dim+d-r) >= (dim-1)s + d >= (dim-1)s + nonzeroVectors.
// If r==0 the last bound is zero as well. Add per-block minima.
func (g grid) lower(pairs []Pair) int {
	h, w := g.Height, g.Width
	count := make([]int, g.nr*g.nc)
	for _, x := range pairs {
		count[x.Block]++
	}
	used := make([]bool, w)
	lower := 0
	for e, t := range count {
		clear(used)
		rows, cols := 0, 0
		for p := range h {
			pos := ((e/g.nc)*h+p)*g.Cols + (e%g.nc)*w
			nonzero := false
			for j, x := range g.a[pos : pos+w] {
				if x != 0 {
					nonzero = true
					used[j] = true
				}
			}
			if nonzero {
				rows++
			}
		}
		for _, v := range used {
			if v {
				cols++
			}
		}
		lower += min((h-1)*t+cols, (w-1)*t+rows)
	}
	return lower
}

type bundle struct {
	pivots, other []int    // block indices
	weights       []uint16 // entries for rest, zero extended on recovery
	ends          []int
}

func (b *bundle) factor(s side, list []int, t int, v, c []uint16) {
	b.pivots = b.pivots[:0]
	b.other = b.other[:0]
	b.weights = b.weights[:0]
	b.ends = b.ends[:0]
	var base basis
	for _, e := range list {
		s.get(e, t, v)
		if at := base.reduce(v, c); at >= 0 {
			base = base.insert(v, c, at, e)
			b.pivots = append(b.pivots, e)
		} else {
			b.other = append(b.other, e)
			b.weights = append(b.weights, c[:len(base)]...)
			b.ends = append(b.ends, len(b.weights))
		}
	}
}

func lift(x uint16) int64 {
	v := int64(x)
	if x > Prime/2 {
		v -= Prime
	}
	return v
}

// Check every lifted dependence against the original values mod 2^64.
// A vanishing vector over the field is not necessarily zero over the
// integers. In particular, r==0 must also go through this check.
func validLift[T value](raw []T, s side, t int, b *bundle, buf []int64) bool {
	begin := 0
	for i, e := range b.other {
		clear(buf)
		for h, z := range b.weights[begin:b.ends[i]] {
			c := lift(z)
			at, step := s.at(b.pivots[h], t)
			for j := range buf {
				buf[j] += c * int64(raw[at])
				at += step
			}
		}
		at, step := s.at(e, t)
		for _, x := range buf {
			if x != int64(raw[at]) {
				return false
			}
			at += step
		}
		begin = b.ends[i]
	}
	return true
}

func (p *program[T]) appendJob(raw []T, s side, group, t int, b *bundle, lifted bool) {
	r := len(b.pivots)
	if r == 0 {
		return
	}
	j := job{group * s.dim, s.dim, r + len(b.other), r, len(p.indices), len(p.coeff), s.row, false}
	p.jobs = append(p.jobs, j)
	p.peak = max(p.peak, r)
	for _, e := range b.pivots {
		p.indices = append(p.indices, s.outer(e, t))
		at, step := s.at(e, t)
		for range s.dim {
			p.coeff = append(p.coeff, raw[at])
			at += step
		}
	}
	begin := 0
	for i, e := range b.other {
		p.indices = append(p.indices, s.outer(e, t))
		offset := len(p.coeff)
		p.coeff = append(p.coeff, make([]T, r)...)
		for h, z := range b.weights[begin:b.ends[i]] {
			v := T(z)
			if lifted {
				v = T(lift(z))
			}
			p.coeff[offset+h] = v
		}
		begin = b.ends[i]
	}
}

func factor[T value](raw []T, g grid, s Split, lifted, follow bool) (program[T], Stats, error) {
	p := program[T]{shape: g.Shape}
	if len(s.ByRow) != g.nr*g.nc || len(s.Witness) > len(raw) {
		return p, Stats{}, ErrSplit
	}
	if _, _, ok := g.check(s.Witness, false); !ok {
		return p, Stats{}, ErrSplit
	}
	stats := Stats{RankLower: len(s.Witness), Lower: g.lower(s.Witness)}
	started := make([]bool, g.Rows)
	var list []int
	var b bundle
	for _, row := range []bool{true, false} {
		a := g.side(row)
		var pref priority
		if follow {
			pref = a.prefer(s.Witness)
		}
		v, c := make([]uint16, a.dim), make([]uint16, a.dim)
		var buf []int64
		if lifted {
			buf = make([]int64, a.dim)
		}
		for group := range a.count / a.span {
			list = list[:0]
			for j := range a.other {
				// Prefer a diagonal pivot, followed by cyclic order. The
				// dense price is order-independent; Q and liftability are not.
				e := a.block(group, (group+j)%a.other)
				if s.ByRow[e] == row {
					list = append(list, e)
				}
			}
			if len(list) == 0 {
				continue
			}
			for t := range a.span {
				stats.Bundles++
				b.factor(a, pref.order(list, t, a.span), t, v, c)
				stats.Rank += len(b.pivots)
				if lifted && !validLift(raw, a, t, &b, buf) {
					stats.Fallbacks++
					b.pivots = append(b.pivots[:0], list...)
					b.other = b.other[:0]
				}
				if len(b.pivots) == 0 {
					continue
				}
				stats.Nonzero++
				p.appendJob(raw, a, group, t, &b, lifted)
				j := &p.jobs[len(p.jobs)-1]
				if row {
					j.fresh = !started[group*a.dim]
					for k := range a.dim {
						started[group*a.dim+k] = true
					}
				} else {
					// A complemented output index marks its initial assignment.
					for k, idx := range p.indices[j.indices:] {
						if !started[idx] {
							p.indices[j.indices+k] = ^idx
							started[idx] = true
						}
					}
				}
			}
		}
	}
	for _, ok := range started {
		if ok {
			stats.ContributingRows++
		}
	}
	if follow && !stats.OptimalRank() {
		return program[T]{}, Stats{}, ErrSplit
	}
	p.full = stats.ContributingRows == g.Rows
	stats.Multiplies = len(p.coeff)
	stats.Additions = stats.Multiplies - stats.ContributingRows
	return p, stats, nil
}

// Compile verifies the independent pairs on both sides and creates
// a prime-field program. The program owns its tables.
func Compile(a []uint16, shape Shape, split Split) (*Matrix, Stats, error) {
	g, err := field(a, shape)
	if err != nil {
		return nil, Stats{}, err
	}
	p, s, err := factor(a, g, split, false, false)
	if err != nil {
		return nil, Stats{}, err
	}
	return &Matrix{p}, s, nil
}

// Project maps signed integers into the field used for planning.
func Project(a []int64) []uint16 {
	f := make([]uint16, len(a))
	for i, x := range a {
		r := x % Prime
		if r < 0 {
			r += Prime
		}
		f[i] = uint16(r)
	}
	return f
}

// CompileInteger chooses a split using projected entries and checks
// the proposed lifts on the original integers. A failed verification
// causes just that bundle to be stored directly. The certificate is
// for the projected matrix. Input slices are not retained.
func CompileInteger(a []int64, shape Shape, opt Options) (*Integer, Stats, Split, error) {
	if !shape.valid(len(a)) {
		return nil, Stats{}, Split{}, ErrShape
	}
	residues := Project(a)
	split, _, err := Assign(residues, shape, opt)
	if err != nil {
		return nil, Stats{}, Split{}, err
	}
	p, s, err := lifted(a, shape, residues, split)
	if err != nil {
		return nil, Stats{}, Split{}, err
	}
	return p, s, split, nil
}

// CompileLifted rechecks an assignment (for example the result of
// Optimize) and its witness on the projection of a, then verifies the
// reconstructed coefficients separately in the integer ring.
func CompileLifted(a []int64, shape Shape, split Split) (*Integer, Stats, error) {
	if !shape.valid(len(a)) {
		return nil, Stats{}, ErrShape
	}
	return lifted(a, shape, Project(a), split)
}
func lifted(a []int64, shape Shape, residues []uint16, split Split) (*Integer, Stats, error) {
	g := grid{shape, residues, shape.Rows / shape.Height, shape.Cols / shape.Width}
	p, s, err := factor(a, g, split, true, false)
	if err != nil {
		return nil, Stats{}, err
	}
	return &Integer{p}, s, nil
}
