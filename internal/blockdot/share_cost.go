//go:build armprobe || chainbench

package blockdot

// Number of ARM instructions on the build path for one table entry.
// Two initial positions are guaranteed. A singleton never earns a slot.
func shareBuildA32(t int) int {
	switch t {
	case 0, 1:
		return 0
	case 2:
		return 14
	case 3:
		return 20
	default:
		return 5*t + 8 - (t & 1)
	}
}

// PickShare4 prices a fixed list of legal plans using only their arrays.
// Ties keep the smaller total footprint, then the earlier policy. Building
// alternatives is charged to preparation even though only one survives.
func PickShare4(src []int8, m, k int) (*Share4, ShareRule) {
	var best *Share4
	var rule ShareRule
	var minSteps int64
	var footprint int64
	for _, choice := range [...]ShareRule{ShareDirect, Share256, ShareTraffic, ShareBalanced, ShareA32} {
		p := TryShare4(src, m, k, choice)
		if p == nil {
			continue
		}
		steps := p.StepsA32()
		size := int64(p.Bytes()) + 4*int64(p.WorkLen4())
		if best == nil || steps < minSteps || steps == minSteps && size < footprint {
			best, rule, minSteps, footprint = p, choice, steps, size
		}
	}
	return best, rule
}

// StepsA32 predicts the data-dependent portion of share_arm.s, counting
// predicated instructions even when they do not store a result. The
// caller, bounds checks and fixed prologue/epilogue are deliberately
// excluded. No operand values or measured timings enter this count.
func (p *Share4) StepsA32() int64 {
	q := &p.table
	steps := 16*int64(len(q.headers)) + 9*int64(len(q.refs))
	if len(q.size) > 0 {
		steps += 4
	}
	for _, n := range q.size {
		steps += int64(shareBuildA32(int(n)))
	}
	for _, h := range q.headers {
		if (h>>20)&2047 != 0 {
			steps += 4
		}
		if u := int(h>>8) & 4095; u > 0 {
			steps += int64(1 + 16*((u+255)/256) + 18*(u/4) + 6*(u%4))
		}
	}
	return steps
}
