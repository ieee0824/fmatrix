//go:build arm.6 && !purego

package corner

// Both source views may overlap the destination. Reading one residue
// before storing its int64 answer is sufficient even on the last row.

//go:noescape
func liftRow(dst, prev *int64, z *uint32, n int, cut uint32)

//go:noescape
func liftPart(dst, prev *int64, z *uint32, n int, cut uint32, initial int64)

//go:noescape
func liftSignedRow(dst, prev *int64, z *uint32, n int, bias, factor uint32, cols *uint8, bits int)

func liftRuns(dst []int64, z []uint32, n int, bias uint32) {
	lift(dst[:n], z[:n], n, bias)
	for base := n; base < len(dst); base += n {
		liftRow(&dst[base], &dst[base-n], &z[base], n, ^bias)
	}
}

func (p *ScaledSwitchPlan) liftRuns(dst []int64, z []uint32) {
	var columns *uint8
	d, n := p.info.TimeShift, p.n
	first := d
	if p.shifts != nil {
		columns = &p.shifts[p.m+2]
		first += p.shifts[2]
	}
	var sum int64
	for j, v := range z[:n] {
		s := first
		if columns != nil {
			s += p.shifts[p.m+2+j]
		}
		sum += (int64((v+p.bias)&p.mask) - int64(p.bias)) << s
		dst[j] = sum
	}
	for i, base := 1, n; i < p.m; i, base = i+1, base+n {
		row := d
		if columns != nil {
			row += p.shifts[2+i]
		}
		liftSignedRow(&dst[base], &dst[base-n], &z[base], n, p.bias, 1<<row, columns, p.info.ResidueBits)
	}
}
