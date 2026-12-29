package tritcarry

import (
	"math/bits"
	"sync"
)

// Eleven permutations paired with sixteen sign choices each. The first
// header is the identity. See docs/TRIT_ORIENT28.md for the cover.
var orientOrders = [11][5]int{
	{0, 1, 2, 3, 4},
	{3, 0, 1, 4, 2},
	{4, 3, 1, 0, 2},
	{0, 3, 1, 2, 4},
	{4, 2, 0, 3, 1},
	{0, 4, 1, 3, 2},
	{3, 4, 1, 2, 0},
	{4, 1, 0, 2, 3},
	{2, 1, 4, 0, 3},
	{3, 1, 2, 4, 0},
	{4, 0, 1, 2, 3},
}

const orientations = 176

type orientation28 struct {
	// One-based signed source row for each transformed row.
	row [5]int8
	// p+125 = (a-3b+9c+13) + 28*(d+3e+4). Each of the
	// transformations is additive in these two digits.
	low  [28]int8
	high [9]int8
}
type orientTables28 struct {
	veto  [256][3]uint64
	items [orientations]orientation28
}

// The common tables occupy 13,536 bytes, independent of the shape.
// Initialize only when the experiment is requested.
var getOrient28 = sync.OnceValue(func() *orientTables28 {
	h := new(orientTables28)
	coeff := [5]int{1, -3, 9, 28, 84}
	for id := range orientations {
		item := &h.items[id]
		var c [5]int
		for j, u := range orientOrders[id/16] {
			s := 1
			if (j == 0) != (u == 0) {
				s = -1
			}
			if id%16&(1<<u) != 0 {
				s = -s
			}
			item.row[j] = int8(s * (u + 1))
			c[u] = s * coeff[j]
		}
		for a := -1; a <= 1; a++ {
			for b := -1; b <= 1; b++ {
				for d := -1; d <= 1; d++ {
					item.low[a-3*b+9*d+13] = int8(a*c[0] + b*c[1] + d*c[2])
				}
				item.high[a+3*b+4] = int8(a*c[3] + b*c[4])
			}
		}
		for high := range 9 {
			for low := range 27 {
				v := item.low[low] + item.high[high]
				if low28Exception[byte(v)] {
					p := byte(28*high + low - 125)
					h.veto[p][id/64] |= 1 << uint(id%64)
				}
			}
		}
	}
	return h
})

func (t *orientation28) encode(p int8) int8 {
	x := int(p) + 125
	return t.low[x%28] + t.high[x/28]
}

func (t *orientTables28) choose(data []int8, parity int) int {
	var u, v uint64
	w := uint64(65535) << 48
	for off := 8 * parity; off < len(data); off += 16 {
		for _, p := range data[off : off+8] {
			q := &t.veto[byte(p)]
			u |= q[0]
			v |= q[1]
			w |= q[2]
		}
		if u&v&w == ^uint64(0) {
			return -1
		}
	}
	if ^u != 0 {
		return bits.TrailingZeros64(^u)
	}
	if ^v != 0 {
		return 64 + bits.TrailingZeros64(^v)
	}
	return 128 + bits.TrailingZeros64(^w)
}

// Orient28 stores the usual Lookup28 data, with independent signed
// row permutations for pairs of five-row panels. Original right and
// output order are unchanged. No data-dependent work inside the dots.
type Orient28 struct {
	linear Linear28
	labels []byte
}

func PackOrient28(a []int8, m, k int) (*Orient28, error) {
	p, err := PackColumns(a, m, k, Lookup28, false)
	if err != nil {
		return nil, err
	}
	t := getOrient28()
	v := new(Orient28)
	for g := 0; g < m/10; g++ {
		z := p.core.data[g*2*k : (g+1)*2*k]
		even := t.choose(z, 0)
		if even < 0 {
			continue
		}
		odd := t.choose(z, 1)
		if odd < 0 || even == 0 && odd == 0 {
			continue
		}
		if v.labels == nil {
			v.labels = make([]byte, 2*(m/10))
		}
		v.labels[2*g], v.labels[2*g+1] = byte(even), byte(odd)
		for parity, id := range [2]int{even, odd} {
			if id == 0 {
				continue
			}
			r := &t.items[id]
			for off := 8 * parity; off < len(z); off += 16 {
				q := z[off : off+8]
				for j, x := range q {
					q[j] = r.encode(x)
				}
			}
		}
	}
	// Recheck the actual new bytes. Failed searches left both streams
	// unmodified, so Lookup28 handles them in the ordinary way.
	v.linear, err = p.CheckLinear28()
	return v, err
}

func (v *Orient28) Bytes() int        { return v.linear.Bytes() + len(v.labels) }
func (v *Orient28) BackingBytes() int { return v.linear.BackingBytes() + cap(v.labels) }
func (v *Orient28) Blocks() (eligible, total, changed int) {
	eligible, total = v.linear.Blocks()
	for _, id := range v.labels {
		if id != 0 {
			changed++
		}
	}
	return
}

// Mul writes the exact m-by-n row-major product for n in {1,2}.
func (v *Orient28) Mul(dst []int32, b []int8, n int) error { return v.apply(dst, b, n, true) }

// MulLookup keeps the transformed data, splits and final row restoration.
// It is a control for the choice of projections inside each run.
func (v *Orient28) MulLookup(dst []int32, b []int8, n int) error { return v.apply(dst, b, n, false) }

func (v *Orient28) apply(dst []int32, b []int8, n int, linear bool) error {
	if v == nil {
		return ErrShape
	}
	if err := v.linear.apply(dst, b, n, linear); err != nil {
		return err
	}
	if len(v.labels) == 0 {
		return nil
	}
	t := getOrient28()
	for u, id := range v.labels {
		if id == 0 {
			continue
		}
		row := (10*(u/2) + (u % 2)) * n
		var a [5][2]int32
		for j := range 5 {
			a[j][0] = dst[row+2*j*n]
			if n == 2 {
				a[j][1] = dst[row+2*j*n+1]
			}
		}
		for j, r := range t.items[id].row {
			y, z := a[j][0], a[j][1]
			if r < 0 {
				r = -r
				y, z = -y, -z
			}
			pos := row + 2*(int(r)-1)*n
			dst[pos] = y
			if n == 2 {
				dst[pos+1] = z
			}
		}
	}
	return nil
}
