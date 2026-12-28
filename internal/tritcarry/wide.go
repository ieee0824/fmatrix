package tritcarry

// WideCode selects a byte alphabet and its matching reconstruction.
type WideCode uint8

const (
	Six    WideCode = iota // scaled base three
	Half87                 // weights 1, 3, 9, 27, 87
	Half84                 // weights 1, 3, 9, 27, 84
)

func (code WideCode) encode(dst, a []int8, m, k int) bool {
	switch code {
	case Six:
		if ok, valid := packBlocks(dst, a, m, k); ok {
			return valid
		}
		return packGo(dst, a, m, k)
	case Half87:
		if ok, valid := packFiveBlocks(dst, a, m, k); ok {
			return valid
		}
		return packFiveGo(dst, a, m, k)
	case Half84:
		if ok, valid := packShortBlocks(dst, a, m, k); ok {
			return valid
		}
		return packShortGo(dst, a, m, k)
	case Lookup28, Shift28:
		if ok, valid := pack28Blocks(dst, a, m, k); ok {
			return valid
		}
		return pack28Go(dst, a, m, k)
	}
	return false
}

type WidePlan struct {
	core    *Plan
	code    WideCode
	overlap bool
}

// PackWide preserves the original six and five projection comparison.
func PackWide(a []int8, m, k int, five bool) (*WidePlan, error) {
	code := Six
	if five {
		code = Half87
	}
	return PackColumns(a, m, k, code, false)
}

func PackWideShort(a []int8, m, k int) (*WidePlan, error) {
	return PackColumns(a, m, k, Half84, false)
}

// PackColumns optionally repeats one or two rows of the last full group.
// This never uses more bytes than the two-bit remainder.
func PackColumns(a []int8, m, k int, code WideCode, overlap bool) (*WidePlan, error) {
	p, err := packPlan(a, m, k, code, overlap)
	if err != nil {
		return nil, err
	}
	return &WidePlan{core: p, code: code, overlap: m%10 != 0 && len(p.last) == 0}, nil
}

func (p *WidePlan) Bytes() int        { return p.core.Bytes() }
func (p *WidePlan) BackingBytes() int { return p.core.BackingBytes() }

func (p *WidePlan) WorkLen(n int) int {
	if p == nil || p.core == nil || !validN(n) || p.core.m < 10 {
		return 0
	}
	return n * p.core.k
}

func validN(n int) bool { return n == 4 || n == 6 || n == 8 }

// Mul reads an unpacked row-major right operand on every invocation.
// The result is row-major. All arguments use disjoint storage.
func (p *WidePlan) Mul(dst []int32, b []int8, n int, w []int8) error {
	if p == nil || p.core == nil || !validN(n) {
		return ErrShape
	}
	q := p.core
	if q.m < 1 || q.k < 128 || len(dst) != q.m*n || len(b) != q.k*n || len(w) < p.WorkLen(n) {
		return ErrShape
	}
	m := q.m / 10 * 10
	if m > 0 {
		out := dst[: m*n : m*n]
		packed := w[: q.k*n : q.k*n]
		if !wideRight(packed, b, q.k, n) {
			rightGo(packed, b, q.k, n)
		}
		size := 2 * (m / 10) * q.k
		p.code.multiply(out, q.data[:size:size], packed, m, q.k, n)
		if p.overlap {
			// The overlap is overwritten by exactly the same product.
			p.code.multiply(dst[(q.m-10)*n:], q.data[size:], packed, 10, q.k, n)
			return nil
		}
	}
	if m == q.m {
		return nil
	}
	if n == 4 {
		return q.remainder(dst[m*n:], b, n)
	}
	return q.remainderWide(dst[m*n:], b, n)
}

// Each pair of adjacent columns is stored as two 8-byte vectors.
// All right pairs from depth t are contiguous before the next depth.
func rightGo(dst, b []int8, k, n int) {
	for t := 0; t < k; t += 8 {
		for j := range n {
			for r := range 8 {
				dst[t*n+8*j+r] = b[(t+r)*n+j]
			}
		}
	}
}

func packFiveGo(dst, a []int8, m, k int) bool {
	return packDigits(dst, a, m, k, 87)
}

func packShortGo(dst, a []int8, m, k int) bool {
	return packDigits(dst, a, m, k, 84)
}

func packDigits(dst, a []int8, m, k, last int) bool {
	return packWeighted(dst, a, m, k, [5]int{1, 3, 9, 27, last})
}

func pack28Go(dst, a []int8, m, k int) bool {
	return packWeighted(dst, a, m, k, [5]int{1, -3, 9, 28, 84})
}

func packWeighted(dst, a []int8, m, k int, weights [5]int) bool {
	for i := 0; i < m; i += 10 {
		for t := range k {
			for r := range 2 {
				x := 0
				for j, u := range weights {
					v := a[(i+2*j+r)*k+t]
					if v < -1 || v > 1 {
						return false
					}
					x += u * int(v)
				}
				dst[(i/10)*2*k+16*(t/8)+8*r+t%8] = int8(x)
			}
		}
	}
	return true
}

func half(a, b int8) int8 { return int8((int16(a) + int16(b)) >> 1) }

func projectFive(p int8) [5]int8 {
	a, b := -3*p, 85*p
	h := half(p, a)
	j := half(b, h)
	c := 85 * j
	f := half(j, c)
	return [5]int8{p, a, b, c, f + 3*a}
}

func recoverFive(p, a, b, c, d int32) [5]int32 {
	h := (p + a) >> 1
	j := (b + h) >> 1
	f := (j + c) >> 1
	// Every final numerator is 256 times an output and fits in int32.
	// The additions before these shifts are modular on purpose.
	return [5]int32{(p + 3*b) >> 8, (j + 3*c) >> 8, (f - h - 3*d) >> 8, (d - f - 3*a) >> 8, (a + 3*p) >> 8}
}

func projectShort(p int8) [5]int8 {
	a, b := -3*p, 85*p
	h := half(a, b)
	j := int8((int16(h) - int16(p)) >> 1)
	l := j >> 2
	return [5]int8{p, a, b, b + 83*l, l + 3*a}
}

func recoverShort(p, a, b, c, d int32) [5]int32 {
	h := (a + b) >> 1
	j := (h - p) >> 1
	l := j >> 2
	return [5]int32{(p + 3*b) >> 8, (l - h - 3*c) >> 8, (c - 3*d) >> 8, (d - l - 3*a) >> 8, (a + 3*p) >> 8}
}

func (code WideCode) multiply(dst []int32, z, w []int8, m, k, n int) {
	var ok bool
	switch code {
	case Six:
		ok = wideSix(dst, z, w, m, k, n)
	case Half87:
		ok = wideFive(dst, z, w, m, k, n)
	case Half84:
		ok = wideShort(dst, z, w, m, k, n)
	case Lookup28, Shift28:
		ok = wide28(dst, z, w, m, k, n, code == Lookup28)
	}
	if !ok {
		code.portable(dst, z, w, m, k, n)
	}
}

func wideShortGo(dst []int32, z, w []int8, m, k, n int) {
	Half84.portable(dst, z, w, m, k, n)
}

func wideGo(dst []int32, z, w []int8, m, k, n int, five bool) {
	code := Six
	if five {
		code = Half87
	}
	code.portable(dst, z, w, m, k, n)
}

func (code WideCode) portable(dst []int32, z, w []int8, m, k, n int) {
	five := code != Six
	project, recover := projectFive, recoverFive
	switch code {
	case Half84:
		project, recover = projectShort, recoverShort
	case Lookup28:
		project, recover = projectLookup28, recover28
	case Shift28:
		project, recover = projectShift28, recover28
	}
	for i := 0; i < m; i += 10 {
		for r := range 2 {
			var acc [6][8]int32
			for t := range k {
				q := z[(i/10)*2*k+16*(t/8)+8*r+t%8]
				at := (t&^7)*n + t%8
				if five {
					for j, v := range project(q) {
						for h := range n {
							acc[j][h] += int32(v) * int32(w[at+8*h])
						}
					}
				} else {
					for j := range 6 {
						for h := range n {
							acc[j][h] += int32(q) * int32(w[at+8*h])
						}
						q *= 3
					}
				}
			}
			for h := range n {
				if five {
					y := recover(acc[0][h], acc[1][h], acc[2][h], acc[3][h], acc[4][h])
					for j, v := range y {
						dst[(i+2*j+r)*n+h] = v
					}
				} else {
					for j := range 5 {
						dst[(i+2*j+r)*n+h] = (acc[j+1][h] - 3*acc[j][h]) >> 8
					}
				}
			}
		}
	}
}

// The same two-bit tail, including right-panel extraction, is used by
// both readers. No extra rows are read to fill a ten-row block.
func (p *Plan) remainderWide(dst []int32, b []int8, n int) error {
	var col [128 * 4]int8
	var out [9 * 4]int32
	rem := p.m % 10
	for s, q := range p.last {
		for h := 0; h < n; h += 4 {
			nc := min(n-h, 4)
			for t := range 128 {
				src := (s*128+t)*n + h
				copy(col[t*nc:(t+1)*nc], b[src:src+nc])
			}
			var err error
			if nc == 4 {
				err = q.Mul4(out[:4*rem], col[:], nil)
			} else {
				err = q.Mul2(out[:2*rem], col[:256])
			}
			if err != nil {
				return err
			}
			for i := range rem {
				for j := range nc {
					v := out[nc*i+j]
					if s == 0 {
						dst[i*n+h+j] = v
					} else {
						dst[i*n+h+j] += v
					}
				}
			}
		}
	}
	return nil
}
