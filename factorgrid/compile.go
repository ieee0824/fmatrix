package factorgrid

import "unsafe"

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

type place struct {
	word  int
	scale int64
}

type stage struct {
	Axis
	address
	prefix, suffix int
	// In order of (old output prefix, remaining input suffix,
	// current output digit, current input digit).
	coeff []int64
}

// Matrix owns an integer circuit. All references to the input matrix
// and the temporary normalized view are dropped after Compile.
type Matrix struct {
	rows, cols       []place
	h, w, work, live int
	stages           []stage
}

type core struct {
	src      view
	row, col []int
	out, in  []uint64
}

func (d core) at(i, j int) uint64 {
	r, c := d.row[i], d.col[j]
	return d.src.at(r, c) / d.out[r] / d.in[c]
}

func signed(x uint64, neg bool) int64 {
	if neg {
		return -int64(x)
	}
	return int64(x)
}

// Make the absolute rows primitive, then the absolute columns.
// This collapses copies even if their relative scales are rational.
func strip(v view, l Layout) (*Matrix, core) {
	p := &Matrix{rows: make([]place, v.rows), cols: make([]place, v.cols),
		h: l.Height, w: l.Width, stages: make([]stage, len(l.Axes))}
	d := core{v, make([]int, p.h), make([]int, p.w), make([]uint64, v.rows), make([]uint64, v.cols)}
	for i, z := range l.Row {
		d.row[z] = i
		g := uint64(0)
		for j := range v.cols {
			g = gcd(g, v.at(i, j))
			if g == 1 {
				break
			}
		}
		d.out[i] = g
		p.rows[i] = place{z, signed(g, v.a[i*v.rs] < 0)}
	}
	for j, z := range l.Col {
		d.col[z] = j
		g := uint64(0)
		for _, i := range d.row {
			g = gcd(g, v.at(i, j)/d.out[i])
			if g == 1 {
				break
			}
		}
		d.in[j] = g
		p.cols[j] = place{z, signed(g, v.a[j*v.cs]^v.a[0] < 0)}
	}
	// The last physical instance initializes an input sum. Earlier
	// instances use the complemented index and add to it in reverse.
	for i, q := range p.rows {
		if d.row[q.word] != i {
			p.rows[i].word = ^q.word
		}
	}
	for i, q := range p.cols {
		if d.col[q.word] != i {
			p.cols[i].word = ^q.word
		}
	}
	return p, d
}

func (p place) index() int {
	if p.word < 0 {
		return ^p.word
	}
	return p.word
}

// Compile infers all factors from the m by n row-major matrix alone.
// No rank or nontrivial product is promised. A one-factor plan may use
// as much memory as dense storage. The exact integer coefficient paths
// require no divisions or floating point at application time.
func Compile(a []int64, m, n int) (*Matrix, error) {
	return compile(a, m, n, false)
}

// CompileShared has the same semantics and operation counts as Compile.
// Equal coefficient tables within each stage are stored once if doing so
// reduces the total size including the indices.
func CompileShared(a []int64, m, n int) (*Matrix, error) {
	return compile(a, m, n, true)
}
func compile(a []int64, m, n int, share bool) (*Matrix, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	p, d := strip(v, l)
	p.build(d, l.Axes, share)
	return p, nil
}

func (p *Matrix) build(d core, axes []Axis, share bool) {
	size := p.w
	volume := p.w
	for _, f := range axes {
		volume = volume / f.Cols * f.Rows
		size = max(size, volume)
	}
	p.live = size
	prev, next := make([]uint64, size), make([]uint64, size)
	for j := range p.w {
		prev[j] = d.at(0, j)
	}
	var cat catalog
	if share {
		cat = newCatalog(size)
	}
	prefix, suffix, tail := 1, p.w, p.h
	tmp := 0
	for i, f := range axes {
		r, c := f.Rows, f.Cols
		suffix /= c
		tail /= r
		tmp = max(tmp, min(r, c))
		count := prefix * suffix
		z := stage{Axis: f, prefix: prefix, suffix: suffix}
		tables := count
		if share && count > 1 {
			u := cat.classify(prev[:count*c], c, suffix)
			mode, _ := layoutCost(r*c, count, u)
			z.address = addressBook(mode, cat.id[:count])
			if mode != 0 {
				tables = u
			}
		}
		z.coeff = make([]int64, tables*r*c)
		for x := range prefix {
			ref := x * r * tail
			for s := range suffix {
				pos := x*suffix + s
				id := z.index(pos)
				reuse := z.mode != 0 && cat.first[id] != pos
				for h := range r {
					start := (id*r + h) * c
					t := z.coeff[start : start+c]
					row := prev[x*c*suffix+s:]
					if reuse {
						// Classification is stable. A representative
						// comes first and already fixes this entire row.
						a := d.change(ref, h*tail, 0, row[0])
						next[(x*r+h)*suffix+s] = a / uint64(t[0])
						continue
					}
					g := uint64(0)
					for j := range c {
						e := d.change(ref, h*tail, j*suffix, row[j*suffix])
						t[j] = int64(e)
						g = gcd(g, e)
					}
					next[(x*r+h)*suffix+s] = g
					for j, val := range t {
						t[j] = int64(uint64(val) / g)
					}
				}
			}
		}
		p.stages[i] = z
		prev, next = next, prev
		prefix *= r
	}
	for _, x := range prev[:p.h] {
		if x != 1 {
			panic("nonprimitive row")
		}
	}
	p.work = size + tmp
}

// The row ratio is independent of all earlier and later input digits.
// Its reduced denominator divides the GCD. Divide before multiplying.
func (d core) change(ref, offset, col int, old uint64) uint64 {
	if offset == 0 {
		return old
	}
	u, b := d.at(ref+offset, col), d.at(ref, col)
	k := gcd(u, b)
	u, b = u/k, b/k
	if old%b != 0 {
		panic("non-integral path")
	}
	return old / b * u
}

// Stats counts all scalar products (including ones) and additions
// for a single right-hand side. A first term incurs no addition.
// Coefficients and IndexBytes count the stored stage payload only.
type Stats struct {
	Multiplies, Additions                     int
	CoreRows, CoreCols, Factors, Coefficients int
	IndexBytes                                int
}

func (p *Matrix) Stats() Stats          { return p.stats(false) }
func (p *Matrix) TransposeStats() Stats { return p.stats(true) }
func (p *Matrix) stats(transpose bool) Stats {
	out := Stats{CoreRows: p.h, CoreCols: p.w, Factors: len(p.stages)}
	out.Multiplies = len(p.rows) + len(p.cols)
	out.Additions = len(p.cols) - p.w
	if transpose {
		out.Additions = len(p.rows) - p.h
	}
	for _, s := range p.stages {
		c := s.Cols
		if transpose {
			c = s.Rows
		}
		out.Coefficients += len(s.coeff)
		out.IndexBytes += len(s.codes)
		count := s.Rows * s.Cols * s.prefix * s.suffix
		out.Multiplies += count
		out.Additions += count - count/c
	}
	return out
}

// WorkLen counts int64 elements. It is independent of batch width.
func (p *Matrix) WorkLen() int { return p.work }
func (p *Matrix) RetainedBytes() uint64 {
	n := uint64(unsafe.Sizeof(*p)) + (uint64(cap(p.rows))+uint64(cap(p.cols)))*uint64(unsafe.Sizeof(place{})) +
		uint64(cap(p.stages))*uint64(unsafe.Sizeof(stage{}))
	for _, s := range p.stages {
		n += uint64(cap(s.coeff))*8 + uint64(cap(s.codes))
	}
	return n
}
