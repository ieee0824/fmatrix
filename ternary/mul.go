package ternary

import "math"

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
	if p.size == 0 {
		return Sizes{}, nil
	}
	if n == 1 && p.one {
		return Sizes{Table: p.oneWords, Output: p.addRows}, nil
	}
	if n == 2 && p.two {
		if p.splitTailRows != 0 {
			return Sizes{Right: p.k % width, Table: p.oneWords, Output: max(2*p.addPairRows, p.splitTailRows)}, nil
		}
		return Sizes{Output: 2 * p.addRows}, nil
	}
	s := Sizes{Table: p.work, Output: 4 * p.addRows}
	if n != 4 {
		if n%4 == 1 && p.one || n%4 == 2 && p.two && p.splitTailRows > 0 {
			s.Table = max(s.Table, p.oneWords)
		}
		s.Right = 4 * p.maxColumns
		s.Output = 4 * p.maxRows
	}
	return s, nil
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
	nr := (p.m-1)/p.rows + 1
	for j := 0; j < n; j += 4 {
		cols := min(4, n-j)
		if cols == 1 && p.one || cols == 2 && p.two {
			return p.short(dst[j:], b[j:], n, cols, w, nr)
		}
		for k0 := 0; k0 < p.k; k0 += width {
			k := min(width, p.k-k0)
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
					if n == 4 {
						right = b[4*k0 : 4*(k0+k)]
					} else {
						right = w.Right[:4*k]
						gather(right, b[k0*n+j:], n, cols)
					}
				}
				if n == 4 && block.first {
					if err := block.plan.Mul4(target[:4*m], right, w.Table); err != nil {
						return err
					}
					continue
				}
				// A parent refers only to this tile's partial output.
				// Reconstruct all rows before adding previous inner tiles.
				out := w.Output[:4*m]
				if err := block.plan.Mul4(out, right, w.Table); err != nil {
					return err
				}
				scatter(target, out, n, cols, !block.first)
			}
		}
	}
	return nil
}

func gather(dst, src []int8, stride, cols int) {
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

func scatter(dst, src []int32, stride, cols int, add bool) {
	if stride == 1 {
		if add {
			for i := range len(src) / 4 {
				dst[i] += src[i*4]
			}
		} else {
			for i := range len(src) / 4 {
				dst[i] = src[i*4]
			}
		}
		return
	}
	if add && stride == 4 {
		for i, v := range src {
			dst[i] += v
		}
		return
	}
	for i := 0; i < len(src); i += 4 {
		j := (i / 4) * stride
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
