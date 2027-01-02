// Package tritmeta stores a small independent integer and a block
// of five-trit symbols in the same number of bytes as the symbols.
// Plans are immutable. A plan can be shared across products.
package tritmeta

import "math"

const (
	// The optimal prefix for an alphabet of 65536 labels has 213 bytes.
	MaxBytes  = 213
	MaxLabels = 1 << 16
	alphabet  = 243
)

// Plan describes a binary tree. Each child of an internal node
// returns a bounded integer and leaves some bytes in its own block.
// Only the root has up to eight bytes of state. A leaf is implicit.
// With n leaves in preorder there are n-1 explicit joins. The right
// child thus starts at index split, including for a one-leaf left side.
type Plan struct {
	n, labels, width, probes int
	radix                    uint64
	tree                     []join
}
type join struct {
	split, left, right, low uint8
	radix                   uint32
}

func (p *Plan) Bytes() int     { return p.n }
func (p *Plan) Labels() int    { return p.labels }
func (p *Plan) Header() int    { return p.width }
func (p *Plan) States() uint64 { return p.radix }

// Probes is the maximum number of stored bytes read for one symbol,
// including the root. The label alone needs only Header bytes.
func (p *Plan) Probes() int { return p.probes }

func limit(w int) uint64 {
	if w == 8 {
		return math.MaxUint64
	}
	return 1<<(8*w) - 1
}

// Even when w==8, do not form 2^64 or a possibly overflowing product.
func fits(q uint64, w, labels int) bool {
	cap := limit(w)
	return q != 0 && q-1 <= cap && uint64(labels-1) <= (cap-(q-1))/q
}

func roundProduct(x, y uint64, bytes int) uint64 {
	return 1 + ((x*y - 1) >> (8 * bytes))
}

// For a block of length n, emit n-min(n,4) bytes and keep a state
// of at most four bytes. The final join keeps both child states.
var ranks = func() (q [MaxBytes + 1]uint64) {
	q[1] = alphabet
	for n := 2; n <= MaxBytes; n++ {
		a, b := n/2, n-n/2
		q[n] = roundProduct(q[a], q[b], min(a, 4)+min(b, 4)-min(n, 4))
	}
	return
}()

func pairRank(n int) uint64 { return ranks[n/2] * ranks[n-n/2] }

// Prefix returns the smallest length that has room for every pair
// (symbols, label), proven for all 2..65536 label counts. The test
// checks each capacity boundary against exact integer powers.
func Prefix(labels int) int {
	if labels < 2 || labels > MaxLabels {
		panic("tritmeta label count")
	}
	l, h := 14, MaxBytes
	for l < h {
		n := (l + h) / 2
		if fits(pairRank(n), 8, labels) {
			h = n
		} else {
			l = n + 1
		}
	}
	return l
}

// New builds a balanced tree with 64-bit arithmetic, at most 28
// byte reads for independent access and no big integers at runtime.
func New(labels int) *Plan {
	n := Prefix(labels)
	p := &Plan{}
	p.init(make([]join, n-1), n, labels, alphabet)
	return p
}

func (p *Plan) init(t []join, n, labels, first int) {
	if n < 14 || n > MaxBytes || labels < 2 || labels > MaxLabels {
		panic("tritmeta dimensions")
	}
	*p = Plan{n: n, width: 8, labels: labels, tree: t[:n-1]}
	p.probes, p.radix = balanced(p.tree, n, 8, uint64(first))
	if !fits(p.radix, 8, labels) {
		panic("tritmeta capacity")
	}
}

func balanced(t []join, n, w int, first uint64) (int, uint64) {
	if n == 1 {
		return 1, first
	}
	a, b := n/2, n-n/2
	u, v := min(4, a), min(4, b)
	x, l := balanced(t[1:], a, u, first)
	y, r := balanced(t[a:], b, v, alphabet)
	t[0] = join{uint8(a), uint8(u), uint8(v), uint8(u + v - w), uint32(r)}
	return max(x+v, y+u), roundProduct(l, r, u+v-w)
}
