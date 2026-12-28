package ternary

// A short panel uses the same left stream as the four-column reader.
// No separate encoding is retained. All active tiles must participate
// to avoid having to prepare two layouts of the same right panel.
type oneReader interface {
	Mul1(dst []int32, b []int8) error
}

type shortReader interface {
	WorkLen1() int
	Mul1(dst []int32, b []int8, table []uint32) error
}

type twoReader interface {
	Mul2(dst []int32, b []int8) error
}

// The caller has already selected the final one or two columns of b and
// dst. Contiguous operands need no gather or initial output buffer.
func (p *Plan) short(dst []int32, b []int8, n, cols int, w Workspace, nr int) error {
	for k0 := 0; k0 < p.k; k0 += width {
		k := min(width, p.k-k0)
		// Only the final inner panel can require two single-column
		// scans. Full panels continue to share their left loads.
		take := cols
		if k < width && cols == 2 && p.splitTailRows != 0 {
			take = 1
		}
		for j := 0; j < cols; j += take {
			if err := p.shortTile(dst[j:], b[j:], n, take, w, nr, k0, k); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Plan) shortTile(dst []int32, b []int8, n, cols int, w Workspace, nr, k0, k int) error {
	var right []int8
	first := (k0 / width) * nr
	for i := range nr {
		row := i * p.rows
		m := min(p.rows, p.m-row)
		q := p.blocks[first+i]
		target := dst[row*n:]
		if q.plan == nil {
			if q.first {
				zero(target, m, n, cols)
			}
			continue
		}
		if right == nil {
			if cols == n {
				right = b[n*k0 : n*(k0+k)]
			} else {
				right = w.Right[:cols*k]
				for r := range k {
					right[r*cols] = b[(k0+r)*n]
					if cols == 2 {
						right[2*r+1] = b[(k0+r)*n+1]
					}
				}
			}
		}
		out := target[:cols*m]
		stage := cols != n || !q.first
		if stage {
			out = w.Output[:cols*m]
		}
		var err error
		if cols == 2 {
			err = q.plan.(twoReader).Mul2(out, right)
		} else if direct, ok := q.plan.(oneReader); ok {
			err = direct.Mul1(out, right)
		} else {
			err = q.plan.(shortReader).Mul1(out, right, w.Table)
		}
		if err != nil {
			return err
		}
		if !stage {
			continue
		}
		if cols == n {
			for j, x := range out {
				target[j] += x
			}
			continue
		}
		for j := range m {
			for h := range cols {
				z := out[j*cols+h]
				if q.first {
					target[j*n+h] = z
				} else {
					target[j*n+h] += z
				}
			}
		}
	}
	return nil
}
