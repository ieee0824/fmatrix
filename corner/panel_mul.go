package corner

// VisitLen is the additional number of int64 words for a row of
// vertical prefixes plus one horizontal prefix per row in a panel.
func (p PanelPlan) VisitLen() int {
	if p.lists == 0 {
		return p.right.limit
	}
	return p.right.side.owners + p.left.limit
}

func (p PanelPlan) buffers(work []WordSlot, z []uint32) bool {
	s, q := p.WorkLen()
	return len(work) >= s && len(z) >= q
}

// Mul writes a row-major product. Scratch has the lengths given by
// WorkLen. The output itself supplies both previous panel boundaries.
func (p PanelPlan) Mul(dst []int64, work []WordSlot, z []uint32) error {
	if p.left == nil || p.right == nil || !fits(len(dst), p.left.side.owners, p.right.side.owners) ||
		!p.buffers(work, z) {
		return ErrShape
	}
	if p.lists == 0 {
		clear(dst)
		return nil
	}
	return p.run(dst, work, z, nil, nil)
}

// Visit emits consecutive row segments without storing m*n entries.
// It visits row panels, then column panels, then rows within that
// rectangle. The callback must not retain or modify the segment.
// Sums needs VisitLen words and must not overlap either scratch array.
func (p PanelPlan) Visit(work []WordSlot, z []uint32, sums []int64, emit func(row, col int, values []int64) error) error {
	if p.left == nil || p.right == nil || emit == nil || len(sums) < p.VisitLen() || !p.buffers(work, z) {
		return ErrShape
	}
	sums = sums[:p.VisitLen()]
	clear(sums)
	return p.run(nil, work, z, sums, emit)
}

func restoreSegment(row, prev []int64, z []uint32, bias uint32, initial int64) {
	if nativeVisits && prev != nil {
		liftPart(&row[0], &prev[0], &z[0], len(z), ^bias, initial)
		return
	}
	for j, x := range z {
		initial += int64(x+bias) - int64(bias)
		v := initial
		if prev != nil {
			v += prev[j]
		}
		row[j] = v
	}
}

func (p PanelPlan) run(dst []int64, work []WordSlot, z []uint32, sums []int64, emit func(int, int, []int64) error) error {
	m, _, n := p.Dims()
	for r, bi := 0, 0; r < m; bi++ {
		h := min(p.left.limit, m-r)
		if emit != nil && p.lists != 0 {
			clear(sums[n:])
		}
		for c, bj := 0, 0; c < n; bj++ {
			width := min(p.right.limit, n-c)
			if p.lists == 0 {
				for i := range h {
					if err := emit(r+i, c, sums[:width:width]); err != nil {
						return err
					}
				}
				c += width
				continue
			}
			mergeStreams(z[:h*width], work[:h+width+2], p.left.events(bi), p.right.events(bj), h, width, p.lists)
			for i := range h {
				src := z[i*width : (i+1)*width]
				if emit == nil {
					base := (r+i)*n + c
					row := dst[base : base+width]
					var prev []int64
					var init int64
					if c > 0 {
						init = dst[base-1]
					}
					if r+i > 0 {
						prev = dst[base-n : base-n+width]
						if c > 0 {
							init -= dst[base-n-1]
						}
					}
					restoreSegment(row, prev, src, p.bias, init)
				} else {
					row := sums[c : c+width : c+width]
					old := row[width-1]
					restoreSegment(row, row, src, p.bias, sums[n+i])
					sums[n+i] = row[width-1] - old
					if err := emit(r+i, c, row); err != nil {
						return err
					}
				}
			}
			c += width
		}
		r += h
	}
	return nil
}
