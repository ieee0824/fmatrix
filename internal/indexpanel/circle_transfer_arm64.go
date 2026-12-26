//go:build !armprobe && !purego

package indexpanel

// Transfer applies a different address calculation to the same plan.
func (p *CircleTen) Transfer(path int) *CircleTransfer {
	if path < 1 || path > 5 {
		panic("unknown register path")
	}
	return &CircleTransfer{p, path}
}

type CircleTransfer struct {
	*CircleTen
	path int
}

//go:noescape
func circleTransferRows(dst *int32, low *uint64, tags *uint16, high, table *uint32, rows, path int)

//go:noescape
func circleDualRows(dst *int32, low *uint64, tags *uint16, high, table *uint32, rows, path int)

func (p *CircleTransfer) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.CircleTen == nil || len(p.low) == 0 || len(dst) != 4*len(p.low) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	fillCircle(work, b, true)
	if p.path >= 4 {
		circleDualRows(&dst[0], &p.low[0], &p.tag[0], &p.high[0], &work[0], len(p.low), p.path)
		return nil
	}
	circleTransferRows(&dst[0], &p.low[0], &p.tag[0], &p.high[0], &work[0], len(p.low), p.path)
	return nil
}
