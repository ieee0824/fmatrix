// Package tritspan tests balanced radix-4 row packing across a long
// reduction. The left matrix is ternary, the right has four int8 columns.
package tritspan

import (
	"errors"
	"math"
)

var (
	ErrShape = errors.New("tritspan: invalid shape or workspace length")
	ErrTrit  = errors.New("tritspan: coefficient outside {-1,0,1}")
)

// Plan owns an immutable, two-bit-per-entry representation.
type Plan struct {
	data []int8
	m, k int
}

// Pack consumes a row-major matrix. k is a positive multiple of 32 and
// 128*k must fit in int32. No input storage is retained.
func Pack(a []int8, m, k int) (*Plan, error) {
	if m < 1 || k < 32 || k%32 != 0 || k > math.MaxInt32/128 || m > math.MaxInt/k || len(a) != m*k {
		return nil, ErrShape
	}
	p := &Plan{data: make([]int8, m*k/4), m: m, k: k}
	if !pack(p.data, a, m, k) {
		return nil, ErrTrit
	}
	return p, nil
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen4() int     { return 4 * p.k }

// Mul4 overwrites row-major dst with A*B. B is row-major [k][4] and
// workspace must contain at least WorkLen4() int8s. The three slices must
// not overlap. Each call packs a fresh right and allocates no heap memory.
func (p *Plan) Mul4(dst []int32, b, work []int8) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(work) < 4*p.k {
		return ErrShape
	}
	mul(dst, p.data, b, work[:4*p.k], p.m, p.k)
	return nil
}

// In each group of eight rows one byte combines rows 0,2,4,6 or
// 1,3,5,7 at the same depth. Every eight depths form two SMMLA lanes.
func packGo(dst, a []int8, m, k int) bool {
	for m >= 8 {
		h := 8
		if m >= 16 {
			h = 16
		}
		for i := 0; i < k; i += 8 {
			for j := range h / 4 {
				for s := range 8 {
					r := 8*(j/2) + j%2
					pos := r*k + i + s
					x, y, z, v := a[pos], a[pos+2*k], a[pos+4*k], a[pos+6*k]
					if uint8(x+1) > 2 || uint8(y+1) > 2 || uint8(z+1) > 2 || uint8(v+1) > 2 {
						return false
					}
					dst[8*j+s] = 64*x + 16*y + 4*z + v
				}
			}
			dst = dst[2*h:]
		}
		m -= h
		a = a[h*k:]
	}
	// Keep short tails exact-sized. Two rows alternate every eight bytes.
	for r := 0; r < m; r += 2 {
		n := min(2, m-r)
		for i := 0; i < k; i += 32 {
			for j := range n {
				for s := range 8 {
					var x int8
					for q := range 4 {
						v := a[(r+j)*k+i+q*8+s]
						if v < -1 || v > 1 {
							return false
						}
						x = x<<2 | v&3
					}
					dst[j*8+s] = x
				}
			}
			dst = dst[8*n:]
		}
	}
	return true
}

func mulGo(dst []int32, data, b, w []int8, m, k int) {
	for i := range k {
		for c := range 4 {
			w[i/8*32+c*8+i%8] = b[4*i+c]
		}
	}
	for m >= 8 {
		h := 8
		if m >= 16 {
			h = 16
		}
		var sum [16][4]int32
		for i := 0; i < k; i += 8 {
			for j := range h / 4 {
				r := 8*(j/2) + j%2
				for s := range 8 {
					x := int32(data[8*j+s])
					for c := range 4 {
						y := int32(w[4*i+c*8+s])
						sum[r][c] += ((x + 32) >> 6) * y
						sum[r+2][c] += ((x + 8) >> 4) * y
						sum[r+4][c] += ((x + 2) >> 2) * y
						sum[r+6][c] += x * y
					}
				}
			}
			data = data[2*h:]
		}
		// All additions and subtractions can wrap modulo 2^32. Each
		// original coefficient is a difference of adjacent prefixes.
		for r := h - 1; r >= 0; r-- {
			for c := range 4 {
				v := sum[r][c]
				if r%8 >= 2 {
					v -= 4 * sum[r-2][c]
				}
				dst[4*r+c] = v
			}
		}
		dst = dst[4*h:]
		m -= h
	}
	for r := 0; r < m; r += 2 {
		n := min(2, m-r)
		var sum [2][4]int32
		for i := 0; i < k; i += 32 {
			for j := range n {
				for s := range 8 {
					x := data[8*j+s]
					for q := range 4 {
						v := int32(x >> 6)
						for c := range 4 {
							sum[j][c] += v * int32(w[4*i+32*q+8*c+s])
						}
						x <<= 2
					}
				}
			}
			data = data[8*n:]
		}
		for j := range n {
			copy(dst[4*(r+j):], sum[j][:])
		}
	}
}

// Mul4Pair uses the same packed Plan as Mul4. On complete 16-row strips,
// it compares two 64-byte LD1s per 16 depths against four LDPs. Partial
// strips use Mul4 for the entire call to avoid transposing the right twice.
func (p *Plan) Mul4Pair(dst []int32, b, work []int8) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(work) < 4*p.k {
		return ErrShape
	}
	if p.m%16 != 0 {
		mul(dst, p.data, b, work[:4*p.k], p.m, p.k)
	} else {
		mulPair(dst, p.data, b, work[:4*p.k], p.m, p.k)
	}
	return nil
}
