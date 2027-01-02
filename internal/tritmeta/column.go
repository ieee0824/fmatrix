package tritmeta

// Maximum represents x[0:D] from one column of a ternary matrix
// together with the maximum number of nonzeros over all columns.
// There are at least two columns, each of height k. Unlike an
// independent label the maximum always dominates nonzeros(x).
type Maximum struct {
	p *Plan
	k int
}

// The first leaf will hold just four trits (81 states). All other
// leaves are unchanged. The right subtree never includes this leaf,
// so all internal divisors are the ordinary ones.
var fourRanks = func() (q [MaxBytes + 1]uint64) {
	q[1] = 81
	for n := 2; n <= MaxBytes; n++ {
		a, b := n/2, n-n/2
		q[n] = roundProduct(q[a], ranks[b], min(a, 4)+min(b, 4)-min(n, 4))
	}
	return
}()

// NewMaximum is length-optimal over every fixed choice of prefix
// trits when the prefix must recover both its data and the maximum.
// For this finite range, the test checks the first attainable length
// and the impossible preceding length with exact powers of three.
func NewMaximum(k int) *Maximum {
	if k < 512 || k > 3072 {
		panic("tritmeta maximum height")
	}
	for n := 14; n <= min(k/5, MaxBytes); n++ {
		labels := 3*(k+1) - 10*n
		q := fourRanks[n/2] * ranks[n-n/2]
		if !fits(q, 8, labels) {
			continue
		}
		p := &Plan{}
		p.init(make([]join, n-1), n, labels, 81)
		return &Maximum{p, k}
	}
	panic("tritmeta missing column prefix")
}
func (m *Maximum) Bytes() int { return m.p.n }

// Trit values in these helpers are 0,1,2 for the signed -1,0,+1.
var powers = [5]byte{1, 3, 9, 27, 81}

func digit(b []byte, i int) byte { return b[i/5] / powers[i%5] % 3 }
func replace(b []byte, i int, x byte) {
	w := powers[i%5]
	a := b[i/5]
	b[i/5] = a - a/w%3*w + x*w
}

// Pack requires a valid maximum computed from the whole matrix.
// If the maximum is at least D=5*n, code it together with digit 0.
// Otherwise omit the (D-maximum)-th zero. Its position is the tag.
// The first digit moves to the omitted position when necessary.
func (m *Maximum) Pack(dst, src []byte, maximum int) {
	n := m.Bytes()
	if maximum < 0 || maximum > m.k {
		panic("tritmeta invalid maximum")
	}
	copy(dst[:n], src[:n])
	d := 5 * n
	first := dst[0] % 3
	label := d + 3*(maximum-d) + int(first)
	if maximum < d {
		zeros := d - maximum
		for label = 0; label < d; label++ {
			if digit(dst, label) == 1 {
				zeros--
				if zeros == 0 {
					break
				}
			}
		}
		if label == d {
			panic("tritmeta witness missing")
		}
		replace(dst, label, first)
	}
	dst[0] /= 3
	m.p.Pack(dst, dst, label)
}

// Unpack restores the five-trit bytes and returns the maximum.
// No bit vector or extra matrix-dependent state is retained.
func (m *Maximum) Unpack(dst, src []byte) int {
	label := m.p.Unpack(dst, src)
	d := 5 * m.Bytes()
	if dst[0] >= 81 {
		panic("tritmeta invalid four-trit leaf")
	}
	dst[0] *= 3
	if label >= d {
		dst[0] += byte((label - d) % 3)
		return d + (label-d)/3
	}
	if label != 0 {
		dst[0] += digit(dst, label)
	}
	replace(dst, label, 1)
	maximum := d
	for i := 0; i <= label; i++ {
		if digit(dst, i) == 1 {
			maximum--
		}
	}
	return maximum
}
