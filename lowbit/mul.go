package lowbit

import "math"

// Mul writes all m*n signed results, or returns an error before
// touching c. It checks k against the largest possible absolute
// product given the two signed widths. No workspace is required.
func (a *Left) Mul(c []int32, b *Right) error {
	if err := a.validate(c, b); err != nil {
		return err
	}
	a.multiply(c, b)
	return nil
}

func (a *Left) multiply(c []int32, b *Right) {
	first := a.native(c, b)
	if first < a.m {
		a.portable(c, b, first)
	}
}

// One scan for every right column, even if a complete decoded matrix
// would not fit. The final panel alone can end inside a coding block.
func (l Left) panels(c []int32, b *Right, work []int8, unit int, decode func([]int8)) error {
	if err := l.validate(c, b); err != nil {
		return err
	}
	if len(work) < unit {
		return ErrWorkspace
	}
	stride := l.pitch * l.width
	m, sums := l.m, l.sum
	strips := min((m+7)/8, len(work)/unit*unit/stride)
	for i := 0; i < m; i += l.m {
		l.m = min(m-i, strips*8)
		l.sum = sums[i : i+l.m]
		l.data = work[:((l.m+7)/8)*stride]
		decode(l.data)
		l.multiply(c[i*b.n:(i+l.m)*b.n], b)
	}
	return nil
}

func (a *Left) validate(c []int32, b *Right) error {
	if a.m == 0 || b.n == 0 || a.k != b.k || a.m > math.MaxInt32/b.n || len(c) != a.m*b.n {
		return ErrShape
	}
	if a.k > math.MaxInt32>>uint(a.width+b.width-2) {
		return ErrRange
	}
	return nil
}

// MulVec handles a fresh, unpacked signed byte vector x of length k.
// The vector and its sum are never retained. No padding is required.
func (a *Left) MulVec(c []int32, x []int8) error {
	if a.m == 0 || len(x) != a.k || len(c) != a.m {
		return ErrShape
	}
	if a.k > math.MaxInt32>>uint(a.width+6) {
		return ErrRange
	}
	var s [1]int32
	if a.width != 8 {
		s[0] = vectorSum(x)
	}
	b := Right{k: a.k, n: 1, width: 8, pitch: a.k, data: x, sum: s[:]}
	return a.Mul(c, &b)
}

func scalarSum(x []int8) int32 {
	var s int32
	for _, v := range x {
		s += int32(v)
	}
	return s
}

// All operations on partial sums use the low 32 bits, including the
// left shifts. The final mathematical answer fits by the check in Mul.
// Arithmetic right shifts are applied only to original signed bytes.
func (a *Left) portable(c []int32, b *Right, first int) {
	d := 8 / b.width
	for i := first; i < a.m; i += 8 {
		offset := i / 8 * a.pitch * a.width
		x := a.data[offset : offset+a.pitch*a.width]
		rows := min(8, a.m-i)
		for j := 0; j < b.n; j += d {
			start := j / d * b.pitch
			y := b.data[start : start+b.k]
			var previous [8]int32
			columns := min(d, b.n-j)
			for col := 0; col < columns; col++ {
				shift := uint((columns - 1 - col) * b.width)
				var dot [8]int32
				if a.width == 4 && shift == 0 {
					dot = four(x, y)
				} else if a.width == 8 && shift == 0 {
					dot = eight(x, y)
				} else {
					dot = prefix(x, y, a.width, shift)
				}
				// Descending order keeps the preceding prefix alive.
				for r := rows - 1; r >= a.width; r-- {
					dot[r] -= (dot[r-a.width] << uint(a.width)) + (b.sum[j+col] << uint(a.width-1))
				}
				for r, v := range dot[:rows] {
					if col != 0 {
						v -= (previous[r] << uint(b.width)) + (a.sum[i+r] << uint(b.width-1))
					}
					c[(i+r)*b.n+j+col] = v
				}
				previous = dot
			}
		}
	}
}

// Use the same loop and eight independent accumulators for full
// bytes as for four-bit prefixes in the pure Go implementation.
func eight(x, y []int8) (out [8]int32) {
	for block := 0; block < len(y); block += 16 {
		a := x[:128]
		for j, v := range y[block:min(block+16, len(y))] {
			z := int32(v)
			out[0] += int32(a[j]) * z
			out[1] += int32(a[16+j]) * z
			out[2] += int32(a[32+j]) * z
			out[3] += int32(a[48+j]) * z
			out[4] += int32(a[64+j]) * z
			out[5] += int32(a[80+j]) * z
			out[6] += int32(a[96+j]) * z
			out[7] += int32(a[112+j]) * z
		}
		x = x[128:]
	}
	return
}

func prefix(x, y []int8, w int, shift uint) (out [8]int32) {
	for t, v := range y {
		z := int32(v >> shift)
		pos := t/16*w*16 + t%16
		for g := range w {
			p := x[pos+16*g]
			for r := g; r < 8; r += w {
				out[r] += int32(p>>uint(8-w-(r-g))) * z
			}
		}
	}
	return
}

// Four packed streams give eight output rows with one shift per byte.
func four(x, y []int8) (out [8]int32) {
	for block := 0; block < len(y); block += 16 {
		a := x[:64]
		for j, v := range y[block:min(block+16, len(y))] {
			z := int32(v)
			p, q, r, s := a[j], a[16+j], a[32+j], a[48+j]
			out[0] += int32(p>>4) * z
			out[1] += int32(q>>4) * z
			out[2] += int32(r>>4) * z
			out[3] += int32(s>>4) * z
			out[4] += int32(p) * z
			out[5] += int32(q) * z
			out[6] += int32(r) * z
			out[7] += int32(s) * z
		}
		x = x[64:]
	}
	return
}
