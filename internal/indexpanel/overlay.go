//go:build !armprobe || overlayprobe

package indexpanel

const (
	overlayRestart = 1 << 15
	overlayBack    = 1 << 25
)

// OverlayPlan enumerates all a-subsets in numeric order. Subtracting
// one fixed right row from each selected vector lets adjacent weight
// layers share the same contiguous storage. No final row is reread.
type OverlayPlan struct {
	n, a, m, p    int
	slots, blocks int
	starts, low   []uint16
	high          []uint32
}

func PackOverlay(left []int8, m, n, width int) (*OverlayPlan, error) {
	return NewOverlay(n, colexWeight(left, m, n), width)
}

// NewOverlay assumes the caller already knows the exact left matrix.
// PackOverlay additionally verifies every entry, including the order.
func NewOverlay(n, a, width int) (*OverlayPlan, error) {
	if n < 6 || n > colexLimit || a < 3 || 2*a > n || width < 8 || width > 14 {
		return nil, ErrShape
	}
	p := min(n-1, width)
	z := p - 1
	first := max(1, a-(n-p))
	last := min(p/2, a)
	lim := min(a, n-p)
	q := &OverlayPlan{n: n, a: a, p: p, m: colexBinomial(n, a),
		starts: make([]uint16, last+1), low: make([]uint16, 0, last*(2*z+1-last)/2),
		high: make([]uint32, lim+1)}
	// Store the z-bit lists in decreasing order of weight. Two
	// consecutive lists double as the two halves of a p-bit list.
	for i := last; i >= first-1; i-- {
		q.starts[i] = uint16(q.slots)
		q.slots += colexBinomial(z, i)
	}
	// Lower lists needed only during construction alternate between
	// the ends. Their lengths never exceed those of the two final
	// lists at the low end of the weight range.
	for i := first - 2; i >= 0; i-- {
		if (first-1-i)&1 == 0 {
			q.starts[i] = uint16(q.slots - colexBinomial(z, i))
		}
	}
	for k := 1; k <= last; k++ {
		for x := k - 1; x < z; x++ {
			v := uint16(colexBinomial(x, k-1) | x<<11)
			if x == k-1 {
				v |= overlayRestart
			}
			q.low = append(q.low, v)
		}
	}
	for j := 0; j <= lim; j++ {
		q.blocks += colexBinomial(n-p, j)
		k := a - j
		if k > p {
			continue
		} // advance the high stack even for an empty block
		back := uint32(0)
		if k > p/2 {
			k = p - k
			back = overlayBack
		}
		q.high[j] = back | uint32(q.starts[k]) | uint32(colexBinomial(p, k))<<13
	}
	return q, nil
}

func (p *OverlayPlan) Rows() int                                      { return p.m }
func (p *OverlayPlan) Bytes() int                                     { return 3 + 2*(len(p.starts)+len(p.low)) + 4*len(p.high) }
func (p *OverlayPlan) WorkLen4() int                                  { return 2 * (p.slots + len(p.high)) }
func (p *OverlayPlan) Mul4(dst []int32, b []int8, w []uint32) error   { return p.mul(dst, b, w, true) }
func (p *OverlayPlan) MulGo4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, false) }

func (p *OverlayPlan) pivot(b []int8) (base, seed, total [4]int32) {
	z := p.p - 1
	for j := range 4 {
		base[j] = int32(b[4*z+j])
		seed[j] = base[j] * int32(p.a)
	}
	if p.a > p.p/2 {
		for i := range z {
			for j := range 4 {
				total[j] += int32(b[4*i+j]) - base[j]
			}
		}
	}
	return
}

func (p *OverlayPlan) mul(dst []int32, b []int8, w []uint32, native bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.n || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if native && p.nativeOverlay(dst, b, w) {
		return nil
	}
	base, seed, total := p.pivot(b)
	colexWrite(w, int(p.starts[0]), [4]int32{})
	level, src, at := 0, 0, 0
	for _, op := range p.low {
		if op&overlayRestart != 0 {
			src, at = int(p.starts[level]), int(p.starts[level+1])
			level++
		}
		x := int(op >> 11 & 15)
		for r := range int(op & 2047) {
			v := colexRead(w, src+r)
			for lane := range 4 {
				v[lane] += int32(b[4*x+lane]) - base[lane]
			}
			colexWrite(w, at, v)
			at++
		}
	}
	stack := w[2*p.slots:]
	colexWrite(stack, 0, seed)
	var mask uint32
	j, x := 0, 0
	at = 0
	for i := range p.blocks {
		if i != 0 {
			mask, j, x = shelfNext(mask, j, x, p.a)
			v := colexRead(stack, j-1)
			for lane := range 4 {
				v[lane] += int32(b[4*(p.p+x)+lane]) - base[lane]
			}
			colexWrite(stack, j, v)
		}
		op := p.high[j]
		v := colexRead(stack, j)
		back := op&overlayBack != 0
		if back {
			for lane := range v {
				v[lane] += total[lane]
			}
		}
		n := int(op >> 13 & 4095)
		for row := range n {
			r := row
			if back {
				r = n - 1 - row
			}
			low := colexRead(w, int(op&8191)+r)
			q := (*[4]int32)(dst[at:])
			for lane := range q {
				if back {
					q[lane] = v[lane] - low[lane]
				} else {
					q[lane] = v[lane] + low[lane]
				}
			}
			at += 4
		}
	}
	return nil
}
