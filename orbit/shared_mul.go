package orbit

// WorkLen returns the required number of int64 words, or zero for an
// invalid width. Products shared across the offset and residual phases
// are saved for just one row group and one right-hand side at a time.
func (p *SharedPlan) WorkLen(width int) int {
	if p == nil || p.n == 0 || width < 1 || width > maxElements/max(p.m, p.n) {
		return 0
	}
	return p.n*width + p.keep
}

func (r sharedRun) product(x int64) int64 {
	if r.magnitude == 1 {
		return x
	}
	return r.magnitude * x
}

// Mul computes y=A*x exactly modulo 2^64, in row-major order.
// x and y may overlap. Work must be disjoint from both.
// Neither compilation input nor dense coefficients are needed.
func (p *SharedPlan) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(y) != p.m*width || len(x) != p.n*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	buf, saved := work[:len(x)], work[len(x):need]
	copy(buf, x)
	for _, e := range p.send {
		src := buf[int(e.child)*width:][:width]
		if e.parent > 0 {
			dst := buf[(int(e.parent)-1)*width:][:width]
			for k, v := range src {
				dst[k] += v
			}
		} else {
			dst := buf[(-int(e.parent)-1)*width:][:width]
			for k, v := range src {
				dst[k] -= v
			}
		}
	}
	for lane := range width {
		firstRow, firstRun, firstTarget := int32(0), int32(0), int32(0)
		for _, block := range p.blocks {
			runs := p.runs[firstRun:block.runEnd]
			var sum int64
			at, used := firstTarget, 0
			for _, r := range runs {
				if r.bias != 0 {
					v := r.product(buf[int(r.column)*width+lane])
					if r.bias > 0 {
						sum += v
					} else {
						sum -= v
					}
					if r.end != at && r.magnitude != 1 {
						saved[used] = v
						used++
					}
				}
				at = r.end
			}
			for j := firstRow; j < block.rowEnd; j++ {
				row := j
				if p.g > 1 {
					row = p.rows[j]
				}
				y[int(row)*width+lane] = sum
			}
			at, used = firstTarget, 0
			for _, r := range runs {
				if r.end == at {
					continue
				}
				var v int64
				if r.bias != 0 && r.magnitude != 1 {
					v = saved[used]
					used++
				} else {
					v = r.product(buf[int(r.column)*width+lane])
				}
				for _, target := range p.targets[at:r.end] {
					if target > 0 {
						y[(int(target)-1)*width+lane] += v
					} else {
						y[(-int(target)-1)*width+lane] -= v
					}
				}
				at = r.end
			}
			firstRow, firstRun, firstTarget = block.rowEnd, block.runEnd, at
		}
	}
	return nil
}
