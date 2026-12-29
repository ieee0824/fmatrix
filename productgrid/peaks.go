package productgrid

import "math/bits"

// For each column count the rows attaining their row maximum here.
// Only the three most specific rows need to be kept. The first is
// the column's own point. The next two suffice to reconstruct its
// coordinates from two points with one fewer nonzero symbol.
type witness struct {
	hits int
	rows [3]int
}

func (w *witness) record(row int, sizes []int) {
	z := min(w.hits, 3)
	w.hits++
	for z > 0 && sizes[w.rows[z-1]] > sizes[row] {
		if z < 3 {
			w.rows[z] = w.rows[z-1]
		}
		z--
	}
	if z < 3 {
		w.rows[z] = row
	}
}

type labels struct {
	n int
	a []int64
	// row and col are indexed by the recovered mixed-radix code.
	row, col []int
	widths   []int
}

func peaks(a []int64, n int) *labels {
	positions := make([]int, 0, n)
	size := make([]int, n)
	board := make([]witness, n)
	for i := range n {
		positions = positions[:0]
		var p, q uint64
		for j, x := range a[i*n : (i+1)*n] {
			if x == 0 {
				return nil
			}
			u, v := mag(x), mag(a[j])
			h, l := bits.Mul64(u, q)
			g, m := bits.Mul64(p, v)
			if h < g || h == g && l < m {
				continue
			}
			if h > g || h == g && l > m || j == 0 {
				positions = positions[:0]
				p, q = u, v
			}
			positions = append(positions, j)
		}
		size[i] = len(positions)
		for _, j := range positions {
			board[j].record(i, size)
		}
	}
	s := &labels{n: n, a: a, row: make([]int, n), col: make([]int, n)}
	mate := make([]int, n)
	seen := make([]bool, n)
	bins := make([][]int, bits.Len(uint(n)))
	for j, w := range board {
		if w.hits == 0 || w.hits&(w.hits-1) != 0 || seen[w.rows[0]] {
			return nil
		}
		mate[w.rows[0]] = j
		seen[w.rows[0]] = true
		h := bits.TrailingZeros(uint(w.hits))
		bins[h] = append(bins[h], j)
	}
	if len(bins[0]) != 1 || bins[0][0] != mate[0] || len(bins[1]) == 0 {
		return nil
	}
	base := mate[0]
	// A pair of nonzero single symbols on different axes has
	// cross ratio one. On the same axis the ratio exceeds one.
	var groups [][]int
outer:
	for _, j := range bins[1] {
		i := board[j].rows[0]
		for h, g := range groups {
			k := g[0]
			if less(mag(a[i*n+base]), mag(a[base]), mag(a[i*n+k]), mag(a[k])) {
				groups[h] = append(groups[h], j)
				continue outer
			}
		}
		if len(groups) == len(bins)-1 {
			return nil
		}
		groups = append(groups, []int{j})
	}
	pos := make([]int, n)
	stride := 1
	for _, g := range groups {
		w := len(g) + 1
		if stride > n/w {
			return nil
		}
		for d, j := range g {
			pos[j] = (d + 1) * stride
		}
		s.widths = append(s.widths, w)
		stride *= w
	}
	if stride != n {
		return nil
	}
	for h := 2; h < len(bins); h++ {
		for _, j := range bins[h] {
			m := board[j].rows
			c, d := mate[m[1]], mate[m[2]]
			if board[c].hits != 1<<(h-1) || board[d].hits != 1<<(h-1) {
				return nil
			}
			x, y := pos[c], pos[d]
			left, right, step := 0, 0, 1
			for _, b := range s.widths {
				u, v := x%b, y%b
				if u != v {
					if u != 0 && v != 0 {
						return nil
					}
					if u == 0 {
						left++
					} else {
						right++
					}
				}
				pos[j] += max(u, v) * step
				x /= b
				y /= b
				step *= b
			}
			if left != 1 || right != 1 {
				return nil
			}
		}
	}
	clear(seen)
	for j, i := range pos {
		if seen[i] {
			return nil
		}
		seen[i] = true
		s.row[i], s.col[i] = board[j].rows[0], j
	}
	return s
}

func (s *labels) at(x, y int) int64 { return s.a[s.row[x]*s.n+s.col[y]] }

// Return a reduced product of two integers for
// |Axy A00 / (Ax0 A0y)| / extra. A zero pair denotes non-integrality.
func (s *labels) cross(x, y int, extra uint64) (uint64, uint64) {
	a, b := mag(s.at(x, y)), mag(s.at(0, 0))
	for _, d := range [3]uint64{mag(s.at(x, 0)), mag(s.at(0, y)), extra} {
		q := gcd(a, d)
		a /= q
		d /= q
		if b%d != 0 {
			return 0, 0
		}
		b /= d
	}
	return a, b
}

// A two-symbol axis exposes only the product of its two diagonal
// entries. The equal-diagonal model therefore requires one exact
// square root per such axis.
func (s *labels) weight(step int) uint64 {
	x, y := s.cross(step, step, 1)
	if x == 0 {
		return 0
	}
	return rootPair(x, y)
}

// CompilePeaks recognizes the same class as Compile. It uses one
// scan of maximum-ratio locations, then verifies the proposed product.
// Both algorithms can choose different valid labels and scale gauges.
func CompilePeaks(a []int64, n int) (*Matrix, error) {
	if n < 2 || len(a)/n != n || len(a)%n != 0 {
		return nil, ErrShape
	}
	s := peaks(a, n)
	if s == nil {
		return nil, ErrGrid
	}
	p := &Matrix{rows: make([]slot, n), cols: make([]slot, n), axes: make([]Axis, len(s.widths))}
	base := make([]uint64, n)
	base[0] = 1
	step := 1
	for h, w := range s.widths {
		var t uint64
		if w == 2 {
			t = s.weight(step)
		} else {
			x, y := s.cross(step, 2*step, 1)
			if x == 0 || y > limit/x {
				return nil, ErrGrid
			}
			t = x * y
		}
		if t < 2 || t > limit/base[0] {
			return nil, ErrGrid
		}
		p.axes[h] = Axis{w, int64(t - 1)}
		// base gives the unscaled kernel against the origin.
		for j := 1; j < w; j++ {
			copy(base[j*step:][:step], base[:step])
		}
		for j := range step {
			base[j] *= t
		}
		step *= w
	}
	g := uint64(0)
	for j, q := range base {
		x := mag(s.at(0, j))
		if x%q != 0 {
			return nil, ErrGrid
		}
		g = gcd(g, x/q)
	}
	for j, q := range base {
		v := s.at(0, j)
		c := mag(v) / q / g
		if c > limit/2 {
			return nil, ErrGrid
		}
		p.cols[j] = slot{s.col[j], signedScale(c, v < 0)}
	}
	c0 := mag(p.cols[0].scale)
	for i, q := range base {
		v := s.at(i, 0)
		x := mag(v)
		if x%q != 0 || x/q%c0 != 0 || x/q/c0 > limit/2 {
			return nil, ErrGrid
		}
		p.rows[i] = slot{s.row[i], signedScale(x/q/c0, (v < 0) != (s.at(0, 0) < 0))}
	}
	if !p.certify(a) {
		return nil, ErrGrid
	}
	return p, nil
}

func signedScale(x uint64, negative bool) int64 {
	if negative {
		return -int64(x)
	}
	return int64(x)
}
