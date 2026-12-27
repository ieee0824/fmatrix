package coindex

// HotPlan reports a realised upper bound (Fee) and a lower bound for
// a fixed choice of dictionary, loss, interval order and support cap.
// Q in Parts counts table entries, Support counts all observed masks.
type HotPlan struct {
	SuffixPlan
	Support                  [MaxGroups]int
	Errors                   [MaxGroups]int
	Lower, Rounds, Evaluated int
}

// Reuse the existing 16-row DP convention: first fee, then fewer
// groups, then longer pieces from the right. Every single bit fits.
func (g *hotEdges) solve(n, m int, regular bool) HotPlan {
	const inf = 1 << 30
	var cut [MaxGroups + 1][129]byte
	var prev, next [129]int
	for j := 1; j <= n; j++ {
		prev[j] = inf
	}
	var best HotPlan
	best.Fee = inf
	for l := 1; l <= min(n, MaxGroups); l++ {
		for j := l; j <= n; j++ {
			mincost := inf
			for i := l - 1; i < j; i++ {
				v := g[voteIndex(i, j)]
				q := int(v & 1023)
				if v == 0 || regular && q > 256 {
					continue
				}
				charge := 6*m + (12*((j-i+7)/8)+1)*min(q, 256) + 24*hotErrors(v)
				sum := prev[i] + charge
				if sum < mincost {
					mincost = sum
					cut[l][j] = byte(i)
				}
			}
			next[j] = mincost
		}
		if next[n] < best.Fee {
			best.Fee, best.Count = next[n], l
		}
		if (l+1)*6*m >= best.Fee {
			break
		}
		prev = next
	}
	for i := best.Count - 1; i >= 0; i-- {
		start := int(cut[i+1][n])
		v := g[voteIndex(start, n)]
		q := int(v & 1023)
		best.Parts[i] = Interval{start, n, min(q, 256)}
		best.Support[i], best.Errors[i] = q, hotErrors(v)
		n = start
	}
	return best
}

func (p *HotPlan) better(other *HotPlan) bool {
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

// PlanHot uses one byte per row for each selected interval. An
// interval may contain up to 768 distinct keys. Whenever Q>256, exact
// returns the number of unit Hamming corrections to keep 256 observed
// keys and map the rest to those keys. It is called at most once per
// interval, with Q (not 256) in the argument. The rows are byte-major,
// as in PlanSuffixes. The evaluator must be deterministic and use the
// same packed data and columns. It may report a negative value on error.
//
// budget is the maximum number of paths to refine, zero for unlimited.
// A finite budget always returns a realised solution no worse under
// the model than the optimum restricted to Q<=256.
func PlanHot(packed []byte, m int, ids []byte, budget int, exact func(Interval) int) (HotPlan, bool) {
	if m < 1 || m > 16384 || len(packed)%m != 0 || len(packed)/m > 16 || len(ids) == 0 || len(ids) > 128 || budget < 0 || exact == nil {
		return HotPlan{}, false
	}
	var seen [128]bool
	for _, j := range ids {
		if int(j/8) >= len(packed)/m || seen[j] {
			return HotPlan{}, false
		}
		seen[j] = true
	}
	var g hotEdges
	g.scan(packed, m, ids)
	best := g.solve(len(ids), m, true)
	rounds, evaluated := 0, 0
	for {
		path := g.solve(len(ids), m, false)
		lower := path.Fee
		unresolved := false
		stop := budget > 0 && rounds >= budget
		for j, p := range path.Parts[:path.Count] {
			addr := voteIndex(p.Start, p.End)
			if g[addr]&hotKnown != 0 {
				continue
			}
			unresolved = true
			if stop {
				break
			}
			p.Q = path.Support[j]
			cost := exact(p)
			if cost < path.Errors[j] || cost > (m-256)*(p.End-p.Start) {
				return HotPlan{}, false
			}
			g.put(p.Start, p.End, p.Q, cost, true)
			path.Fee += 24 * (cost - path.Errors[j])
			path.Errors[j] = cost
			evaluated++
		}
		if !unresolved || stop {
			if !unresolved {
				best = path
			}
			best.Lower, best.Rounds, best.Evaluated = lower, rounds, evaluated
			return best, true
		}
		if path.better(&best) {
			best = path
		}
		rounds++
	}
}
