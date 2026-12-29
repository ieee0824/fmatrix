package factorgrid

import "errors"

// JohnsonMethod selects an exact circuit after the same dense recognition.
type JohnsonMethod uint8

const (
	// SubsetSums applies full inclusion on both sides of the diagonal.
	SubsetSums JohnsonMethod = iota
	// EdgeDegrees sums the edges of the complete graph and its vertex stars.
	EdgeDegrees
	// TwoAnchors shares partial edge sums at two distinguished vertices.
	TwoAnchors
	// ThreeAnchors computes all nonincident sums using three vertices.
	ThreeAnchors
	// ComplementPairs folds the middle layer into two coupled transforms.
	ComplementPairs
	// PrunedPairs removes the next-to-top output of one transform.
	PrunedPairs
	// SplitPairs diagonalizes the lower layers using integer half coefficients.
	SplitPairs
	// RedirectPairs uses the SplitPairs arithmetic with redirected reads.
	RedirectPairs
	// DualSums complements the input labels and uses the full sums.
	DualSums
)

// ErrLayerMethod means the chosen circuit does not cover this layer.
var ErrLayerMethod = errors.New("factorgrid: unsupported Johnson circuit")

// Edge (i,j), i<j, has rank j*(j-1)/2+i. For distance weights
// 1,2,4 the result is x_ij+2*(T-d_i)+2*(T-d_j), where T is the
// total weight and d_i is the degree. Each of the routines below
// builds the same k offsets in d, without relying on exact division.
func (p *Johnson) edges(x []int64) {
	d := x[p.n:]
	x = x[:p.n]
	switch p.method {
	case EdgeDegrees:
		degrees(x, d)
	case TwoAnchors:
		twoVertex(x, d)
	case ThreeAnchors:
		threeVertex(x, d)
	}
	for j := 1; j < len(d); j++ {
		y := x[:j]
		b := d[j]
		for i := range y {
			y[i] += d[i] + b
		}
		x = x[j:]
	}
}

func degrees(x, d []int64) {
	t := x[0]
	d[0], d[1] = t, t
	x = x[1:]
	for j := 2; j < len(d); j++ {
		u := x[:j]
		s := u[0]
		d[0] += s
		for i := 1; i < j; i++ {
			d[i] += u[i]
			s += u[i]
		}
		t += s
		d[j] = s
		x = x[j:]
	}
	for i, v := range d {
		d[i] = 2 * (t - v)
	}
}

// Sweep from larger to smaller vertices. Before processing i,
// d[i] is the sum of u_ij with j>i, afterwards the entire star.
func twoVertex(x, d []int64) {
	k := len(d)
	last := x[len(x)-k+1:]
	a, b := last[0], last[1]
	s := a + b
	for j := 2; j < k-1; j++ {
		d[j] = last[j]
		s += last[j]
	}
	d[k-1] = s
	x = x[:len(x)-k+1]
	g := d[k-2]
	for i := k - 2; i >= 2; i-- {
		u := x[len(x)-i:]
		x = x[:len(x)-i]
		a += u[0]
		b += u[1]
		if i < k-2 {
			g += d[i]
		}
		s = d[i] + u[0] + u[1]
		for j := 2; j < i; j++ {
			d[j] += u[j]
			s += u[j]
		}
		d[i] = s
	}
	c := g + b
	t := c + a + x[0]
	d[0], d[1] = 2*c, 2*(g+a)
	for i := 2; i < k; i++ {
		d[i] = 2 * (t - d[i])
	}
}

// Reuse p_i = u_0i + sum_{j>i} u_ij and v_i = u_1i + p_i
// to form A=u_01+sum v_i and G=sum p_i for i>=3.
// B=u_02+sum u_2i and C=u_12 give T=A+B+C. Then
// T-d_0=C+sum_{i>=3} d_i-G, T-d_1=B+G and T-d_2=A.
func threeVertex(x, d []int64) {
	k := len(d)
	last := x[len(x)-k+1:]
	g := last[0]
	v := g + last[1]
	a, b, c := x[0]+v, x[1]+last[2], x[2]
	s := v + last[2]
	for j := 3; j < k-1; j++ {
		d[j] = last[j]
		s += last[j]
	}
	d[k-1] = s
	e := c + s
	x = x[:len(x)-k+1]
	for i := k - 2; i >= 3; i-- {
		u := x[len(x)-i:]
		x = x[:len(x)-i]
		p := d[i] + u[0]
		g += p
		v := p + u[1]
		a += v
		b += u[2]
		s = v + u[2]
		for j := 3; j < i; j++ {
			d[j] += u[j]
			s += u[j]
		}
		d[i] = s
		e += s
	}
	t := a + b + c
	d[0], d[1], d[2] = 2*(e-g), 2*(b+g), 2*a
	for i := 3; i < k; i++ {
		d[i] = 2 * (t - d[i])
	}
}

func mapEdgeSavings(m JohnsonMethod) int {
	switch m {
	case ThreeAnchors:
		return 6
	case TwoAnchors:
		return 4
	default:
		return 2
	}
}
