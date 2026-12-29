package tritcarry

import "math"

// FringePlan keeps the full 18-row blocks of NinePlan. The last 0..17
// rows use one contiguous two-bit payload without 128-wide plans.
// All three right widths use the same left.
type FringePlan struct {
	bulk NinePlan
	data []int8
	m    int
}

func PackFringe(a []int8, m, k int) (*FringePlan, error) {
	if m < 1 || k < 128 || k > MaxInner || k%128 != 0 || m > math.MaxInt/k || len(a) != m*k {
		return nil, ErrShape
	}
	head := m / 18 * 18
	split := head / 9 * 2 * k
	data := make([]int8, split+(m-head)*(k/4))
	p := &FringePlan{bulk: NinePlan{m: head, k: k, data: data[:split:split]}, data: data, m: m}
	if head != 0 && !packNine(p.bulk.data, a[:head*k:head*k], head, k) {
		return nil, ErrTrit
	}
	for i := head; i < m; i += 4 {
		t := min(m-i, 4)
		last := split + t*(k/4)
		in := a[i*k : (i+t)*k : (i+t)*k]
		if !packFringeBlock(data[split:last:last], in, t, k) {
			return nil, ErrTrit
		}
		split = last
	}
	return p, nil
}

func (p *FringePlan) Bytes() int        { return len(p.data) }
func (p *FringePlan) BackingBytes() int { return cap(p.data) }
func (p *FringePlan) WorkLen(n int) int { return p.bulk.WorkLen(n) }

// Positions encoded in byte i of a t-by-k block. Each group of 16
// lanes follows the right in order. For t=3 the fourth group of
// columns is shared across the three code vectors.
func fringeOffsets(i, t, k int) [4]int {
	j := i % 16
	switch t {
	case 1:
		q := i/16*64 + j
		return [4]int{q, q + 16, q + 32, q + 48}
	case 2:
		q := i/16*32 + j
		return [4]int{q, q + k, q + 16, q + 16 + k}
	case 3:
		base, row := i/48*64, i/16%3
		q := base + 16*row + j
		return [4]int{q, q + k, q + 2*k, row*k + base + 48 + j}
	default:
		return [4]int{i, i + k, i + 2*k, i + 3*k}
	}
}

func packFringeGo(z, a []int8, t, k int) bool {
	for i := range z {
		var code int8
		for _, pos := range fringeOffsets(i, t, k) {
			v := a[pos]
			if v < -1 || v > 1 {
				return false
			}
			code = 4*code + v
		}
		z[i] = code
	}
	return true
}

// Mul accumulates each block over the full inner dimension.
// dst, b and w must be disjoint.
func (p *FringePlan) Mul(dst []int32, b []int8, n int, w []int8) error {
	return p.multiply(dst, b, n, w, false)
}

// MulChunked is a control: same bytes and kernel, but finish each
// set of 128 columns and add the partial products.
func (p *FringePlan) MulChunked(dst []int32, b []int8, n int, w []int8) error {
	return p.multiply(dst, b, n, w, true)
}

func (p *FringePlan) startFringe(dst []int32, b []int8, n int, w []int8) error {
	if p == nil || p.m < 1 || (n != 1 && n != 2 && n != 4) || len(dst) != p.m*n || len(b) != p.bulk.k*n || len(w) < p.WorkLen(n) {
		return ErrShape
	}
	head := p.bulk.m
	if head != 0 {
		rows := 36
		if n == 4 {
			rows = 18
		}
		stop := head * n
		if err := p.bulk.Mul(dst[:stop:stop], b, n, rows, w); err != nil {
			return err
		}
	}
	return nil
}

func (p *FringePlan) multiply(dst []int32, b []int8, n int, w []int8, chunk bool) error {
	if err := p.startFringe(dst, b, n, w); err != nil {
		return err
	}
	head, k := p.bulk.m, p.bulk.k
	at := len(p.bulk.data)
	for i := head; i < p.m; i += 4 {
		t := min(4, p.m-i)
		last := at + t*(k/4)
		out := dst[i*n : (i+t)*n : (i+t)*n]
		z := p.data[at:last:last]
		if chunk && k > 128 {
			fringeChunks(out, z, b, t, k, n)
		} else {
			fringeMul(out, z, b, t, k, n)
		}
		at = last
	}
	return nil
}

func fringeChunks(dst []int32, z, b []int8, t, k, n int) {
	var tmp [16]int32
	for col := 0; col < k; col += 128 {
		out := dst
		if col != 0 {
			out = tmp[:len(dst)]
		}
		end := col + 128
		fringeMul(out, z[t*col/4:t*end/4], b[col*n:end*n], t, 128, n)
		if col != 0 {
			for i := range dst {
				dst[i] += tmp[i]
			}
		}
	}
}

func fringeMul(dst []int32, z, b []int8, t, k, n int) {
	if !nativeFringe(dst, z, b, t, k, n) {
		mulFringeGo(dst, z, b, t, k, n)
	}
}

// Portable direct decoding, independent of the deferred SIMD sums.
// At each step the lower digits have magnitude at most 21 < 32.
func mulFringeGo(dst []int32, z, b []int8, t, k, n int) {
	clear(dst)
	for i, word := range z {
		for _, pos := range fringeOffsets(i, t, k) {
			x := (int32(word) + 32) >> 6
			word <<= 2
			row, col := pos/k, pos%k
			for j := range n {
				dst[row*n+j] += x * int32(b[col*n+j])
			}
		}
	}
}
