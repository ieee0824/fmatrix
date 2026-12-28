package ternary

import (
	"math"

	"fmatrix/internal/tritvector"
)

// Sizes reports element counts for one call. Only Table counts toward
// Options.TableBytes, and its storage is reused for every tile.
type Sizes struct {
	Right  int // int8
	Table  int // uint32
	Output int // int32
}

func (s Sizes) Bytes() int64 { return int64(s.Right) + 4*int64(s.Table) + 4*int64(s.Output) }

// Workspace buffers need not be cleared between calls. They may be larger
// than the sizes requested but must not overlap one another or the operands.
type Workspace struct {
	Right  []int8
	Table  []uint32
	Output []int32
}

// Make allocates reusable scratch for the recorded element counts.
func (s Sizes) Make() Workspace {
	return Workspace{make([]int8, s.Right), make([]uint32, s.Table), make([]int32, s.Output)}
}

// Sizes validates n and bounds all byte offsets before any output writes.
func (p *Plan) Sizes(n int) (Sizes, error) {
	if p == nil || p.m == 0 || p.k == 0 || n < 1 || n > math.MaxInt/p.k || n > (math.MaxInt/4)/p.m {
		return Sizes{}, ErrShape
	}
	if n > 4 {
		return p.scratch[0], nil
	}
	return p.scratch[n], nil
}

// Mul computes dst=A*b with row-major b of shape k×n and dst of shape
// m×n. The buffers must not overlap. The method overwrites all of dst
// and does not allocate. A plan may be used with different n on each call.
func (p *Plan) Mul(dst []int32, b []int8, n int, w Workspace) error {
	s, err := p.Sizes(n)
	if err != nil || len(b) != p.k*n || len(dst) != p.m*n || len(w.Right) < s.Right ||
		len(w.Table) < s.Table || len(w.Output) < s.Output {
		return ErrShape
	}
	if p.size == 0 {
		clear(dst)
		return nil
	}
	if len(p.blocks) == 1 && n <= 4 && p.lanes(p.k, n) == n {
		return runBlock(p.blocks[0].plan, dst, b, w.Table, n)
	}
	nr := (p.m-1)/p.rows + 1
	for j := 0; j < n; j += 4 {
		cols := min(4, n-j)
		for k0 := 0; k0 < p.k; k0 += width {
			k := min(width, p.k-k0)
			lanes := p.lanes(k, cols)
			var right []int8
			first := (k0 / width) * nr
			for i := range nr {
				row := i * p.rows
				m := min(p.rows, p.m-row)
				block := p.blocks[first+i]
				target := dst[row*n+j:]
				if block.plan == nil {
					if block.first {
						zero(target, m, n, cols)
					}
					continue
				}
				if right == nil {
					if n == lanes {
						right = b[n*k0 : n*(k0+k)]
					} else {
						right = w.Right[:lanes*k]
						gather(right, b[k0*n+j:], n, cols, lanes)
					}
				}
				if !block.first && p.adds(k, n) {
					if err := block.plan.(*tritvector.Plan).Add2(target[:2*m], right); err != nil {
						return err
					}
					continue
				}
				// The remaining readers need their own partial sums.
				stage := n != lanes || !block.first
				var out []int32
				if stage {
					out = w.Output[:lanes*m]
				} else {
					out = target[:lanes*m]
				}
				if err := runBlock(block.plan, out, right, w.Table, lanes); err != nil {
					return err
				}
				if stage {
					scatter(target, out, n, cols, lanes, !block.first)
				}
			}
		}
	}
	return nil
}

func gather(dst, src []int8, stride, cols, lanes int) {
	if lanes < 4 {
		for j, h := 0, 0; j < len(dst); j, h = j+lanes, h+stride {
			dst[j] = src[h]
			if lanes >= 2 {
				dst[j+1] = src[h+1]
			}
			if lanes == 3 {
				dst[j+2] = src[h+2]
			}
		}
		return
	}
	if stride == 1 {
		for i, v := range src[:len(dst)/4] {
			d := dst[i*4 : i*4+4]
			d[0], d[1], d[2], d[3] = v, 0, 0, 0
		}
		return
	}
	if cols == 4 {
		for i := 0; i < len(dst); i += 4 {
			j := (i / 4) * stride
			copy(dst[i:i+4], src[j:j+4])
		}
		return
	}
	for i := 0; i < len(dst); i += 4 {
		j := (i / 4) * stride
		row := dst[i : i+4]
		clear(row[cols:])
		copy(row, src[j:j+cols])
	}
}

func zero(dst []int32, m, stride, cols int) {
	if stride == cols {
		clear(dst[:stride*m])
		return
	}
	for i := range m {
		clear(dst[i*stride : i*stride+cols])
	}
}

func scatter(dst, src []int32, stride, cols, lanes int, add bool) {
	if stride == lanes {
		if add {
			for i, x := range src {
				dst[i] += x
			}
		} else {
			copy(dst, src)
		}
		return
	}
	if stride == 1 {
		for i := range len(src) / 4 {
			if add {
				dst[i] += src[4*i]
			} else {
				dst[i] = src[4*i]
			}
		}
		return
	}
	for i, j := 0, 0; i < len(src); i, j = i+lanes, j+stride {
		row := dst[j : j+cols]
		if add {
			for h := range row {
				row[h] += src[i+h]
			}
		} else {
			copy(row, src[i:i+cols])
		}
	}
}
