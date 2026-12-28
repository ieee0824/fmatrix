//go:build !armprobe || (gateprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

// GatePrime returns a four-ID plan only when the frozen rule selects
// it. If the second result is false and err is nil, the caller reuses p
// directly with the early scanner. No choice remains in the product.
func (p *Arbor) GatePrime(useRemainders bool) (*Quads, bool, error) {
	if p == nil || p.mode != ArborCenter || p.k != 128 || p.m <= 0 {
		return nil, false, ErrShape
	}
	start := 17 + 2*int(p.data[0])
	rows := p.data[start:]
	total := int64(len(rows) - p.m)
	wide := total >= 4*int64(p.m)
	if useRemainders {
		var tail int64
		for i := 0; i < len(rows); {
			n := int(rows[i])
			tail += int64(n & 3)
			i += 1 + n
		}
		// T=4Q+R. Keep the equality on the two-at-a-time path.
		wide = total > 3*tail+int64(p.m)
	}
	if !wide {
		return nil, false, nil
	}
	return quadStream(p.data, start, p.m, QuadsPrime), true, nil
}
