package coindex

// A32Plan minimizes the instruction terms in docs/A32_PRICE.md. Fee and
// Lower include the row scan and dispatch but not the wrapper constant.
// Repair counts INSTRUCTIONS for each group's signed patches, without
// the one-time cost of entering the patch routine.
type A32Plan struct {
	SuffixPlan
	Support, Repair          [MaxGroups]int
	Lower, Rounds, Evaluated int
}

func a32Table(width, q int) int {
	d := (width + 7) / 8
	if d > 3 {
		return 419*d + 92 + (15*d+6)*q
	}
	fee := 419*d + 91 + (12*d+1)*q
	if d == 2 {
		fee++
	}
	return fee
}

func a32Scan(m, groups int) int {
	jump := 2 * min(6, groups&7)
	switch {
	case groups == 8:
		jump = 27
	case groups == 16:
		jump = 25
	case groups > 8:
		jump++
	}
	return (10+6*groups)*m + jump
}

// With at most 16 8-bit pieces a regular solution costs <= 1,798,139.
// An edge above the 21-bit ceiling can never appear in a winning plan.
// Retaining it (saturated) preserves the interval feasibility frontier.
const a32Limit = (1 << 21) - 1

// The same 32-bit cells initially hold the rare-row count from scan.
// Price a table once, outside the innermost loop of every future DP.
func (g *hotEdges) a32Price(n int) {
	for j := 1; j <= n; j++ {
		for i := j - 1; i >= 0; i-- {
			v := g[voteIndex(i, j)]
			if v == 0 {
				break
			}
			q := int(v & 1023)
			fee := a32Table(j-i, min(q, 256)) + 13*hotErrors(v)
			g.put(i, j, q, fee, q <= 256)
		}
	}
}

// The scan is a function only of the final number of intervals. Keep
// one minimum table cost per (count, end) and add the scan at the end.
// A suffix with too many distinct masks cannot regain feasibility by
// extending it to the left.
func (g *hotEdges) a32Solve(n, m int, regular bool) A32Plan {
	const inf = 1 << 30
	var cut [MaxGroups + 1][129]byte
	var prev, next [129]int
	for j := 1; j <= n; j++ {
		prev[j] = inf
	}
	var best A32Plan
	best.Fee = inf
	for count := 1; count <= min(n, MaxGroups); count++ {
		if (10+6*count)*m >= best.Fee {
			break
		}
		for j := count; j <= n; j++ {
			value := inf
			for i := j - 1; i >= count-1; i-- {
				v := g[voteIndex(i, j)]
				if v == 0 || regular && v&1023 > 256 {
					break
				}
				if sum := prev[i] + hotErrors(v); sum <= value {
					value = sum
					cut[count][j] = byte(i)
				}
			}
			next[j] = value
		}
		if fee := next[n] + a32Scan(m, count); fee < best.Fee {
			best.Fee, best.Count = fee, count
		}
		prev = next
	}
	for i := best.Count - 1; i >= 0; i-- {
		start := int(cut[i+1][n])
		v := g[voteIndex(start, n)]
		q := int(v & 1023)
		best.Parts[i] = Interval{start, n, min(q, 256)}
		best.Support[i] = q
		best.Repair[i] = hotErrors(v) - a32Table(n-start, min(q, 256))
		n = start
	}
	return best
}

func (p *A32Plan) better(other *A32Plan) bool {
	if p.Fee != other.Fee {
		return p.Fee < other.Fee
	}
	if p.Count != other.Count {
		return p.Count < other.Count
	}
	for i := p.Count - 1; i >= 0; i-- {
		if p.Parts[i].Start != other.Parts[i].Start {
			return p.Parts[i].Start < other.Parts[i].Start
		}
	}
	return false
}

// PlanA32 searches consecutive groups in ids order. As in PlanHot,
// packed is byte-major. For support Q>256, charge returns 13 times the
// number of additions plus 17 times the number of subtractions for a
// deterministic rule that retains 256 observed masks. Negative values
// signal failure. With nil charge only uncorrected tables are allowed.
// A zero budget requests certification; a positive budget caps passes.
func PlanA32(packed []byte, m int, ids []byte, budget int, charge func(Interval) int) (A32Plan, bool) {
	if m < 1 || m > 16384 || len(packed)%m != 0 || len(packed)/m > 16 || len(ids) == 0 || len(ids) > 128 || budget < 0 {
		return A32Plan{}, false
	}
	var seen [128]bool
	for _, j := range ids {
		if int(j/8) >= len(packed)/m || seen[j] {
			return A32Plan{}, false
		}
		seen[j] = true
	}
	var g hotEdges
	g.scan(packed, m, ids)
	g.a32Price(len(ids))
	best := g.a32Solve(len(ids), m, true)
	best.Lower = best.Fee
	if charge == nil || m <= 256 {
		return best, true
	}
	rounds, evaluated := 0, 0
	for {
		// Give every path in the second DP the startup fee. It is
		// exact for any path with patches. A clean path is already
		// available (without this surcharge) in the incumbent.
		path := g.a32Solve(len(ids), m, false)
		path.Fee += 65
		if !path.better(&best) {
			best.Lower, best.Rounds, best.Evaluated = best.Fee, rounds, evaluated
			return best, true
		}
		lower := path.Fee
		changed := false
		for i, p := range path.Parts[:path.Count] {
			if g[voteIndex(p.Start, p.End)]&hotKnown != 0 {
				continue
			}
			if budget > 0 && rounds >= budget {
				best.Lower, best.Rounds, best.Evaluated = lower, rounds, evaluated
				return best, true
			}
			base := a32Table(p.End-p.Start, 256)
			p.Q = path.Support[i]
			cost := charge(p)
			if cost < path.Repair[i] || cost > 17*(m-256)*(p.End-p.Start) {
				return A32Plan{}, false
			}
			g.put(p.Start, p.End, p.Q, min(a32Limit, base+cost), true)
			path.Fee += cost - path.Repair[i]
			path.Repair[i] = cost
			evaluated++
			changed = true
		}
		if !changed {
			path.Lower, path.Rounds, path.Evaluated = path.Fee, rounds, evaluated
			return path, true
		}
		if path.better(&best) {
			best = path
		}
		rounds++
	}
}
