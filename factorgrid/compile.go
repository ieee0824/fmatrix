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
	prefix, suffix int
	// In order of (old output prefix, remaining input suffix,
	// current output digit, current input digit).
	coeff []int64
}

// Matrix owns an integer circuit. All references to the input matrix
// and the temporary normalized view are dropped after Compile.
type Matrix struct {
	rows, cols []place
	h, w, work int
	stages     []stage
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
		p.cols[j] = place{z, signed(g, v.a[j]^v.a[0] < 0)}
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
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	p, d := strip(v, l)
	size := max(p.h, p.w)
	prev, next := make([]uint64, size), make([]uint64, size)
	for j := range p.w {
		prev[j] = d.at(0, j)
	}
	prefix, suffix, tail := 1, p.w, p.h
	tmp := 0
	for i, f := range l.Axes {
		r, c := f.Rows, f.Cols
		suffix /= c
		tail /= r
		tmp = max(tmp, min(r, c))
		z := stage{f, prefix, suffix, make([]int64, prefix*suffix*r*c)}
		for x := range prefix {
			ref := x * r * tail
			for s := range suffix {
				for h := range r {
					start := ((x*suffix+s)*r + h) * c
					t := z.coeff[start : start+c]
					g := uint64(0)
					for j := range c {
						// Changing this output digit always has the
						// same ratio across past and future input digits.
						u, b := d.at(ref+h*tail, j*suffix), d.at(ref, j*suffix)
						k := gcd(u, b)
						u, b = u/k, b/k
						old := prev[(x*c+j)*suffix+s]
						if old%b != 0 {
							panic("non-integral path")
						}
						e := old / b * u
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
	return p, nil
}

// Stats counts all scalar products (including ones) and additions
// for a single right-hand side. A first term incurs no addition.
type Stats struct {
	Multiplies, Additions                     int
	CoreRows, CoreCols, Factors, Coefficients int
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
		out.Multiplies += len(s.coeff)
		out.Additions += len(s.coeff) - len(s.coeff)/c
	}
	return out
}

// WorkLen counts int64 elements. It is independent of batch width.
func (p *Matrix) WorkLen() int { return p.work }
func (p *Matrix) RetainedBytes() uint64 {
	n := uint64(unsafe.Sizeof(*p)) + (uint64(cap(p.rows))+uint64(cap(p.cols)))*uint64(unsafe.Sizeof(place{})) +
		uint64(cap(p.stages))*uint64(unsafe.Sizeof(stage{}))
	for _, s := range p.stages {
		n += uint64(cap(s.coeff)) * 8
	}
	return n
}
