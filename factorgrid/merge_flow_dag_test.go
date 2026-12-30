package factorgrid

import "testing"

// Check the sign rule on arbitrary topologically ordered circuits,
// independently of the matrix compiler, buckets, and event order.
// Unlike an interval tree, a gate here can even reuse the same source.
func TestMergeFlowAbstractDAG(t *testing.T) {
	type gate struct {
		l, r int
		sub  bool
	}
	state := uint32(4813)
	draw := func(n int) int { state = state*1664525 + 1013904223; return int(state>>4) % n }
	var deferredBad, improved, worse int
	for trial := range 30000 {
		d, tally := 1+draw(10), 1+draw(50)
		n := d + tally
		cost := tally
		ops := make([]gate, n)
		v, need := make([]int64, n), make([]int, n)
		for i := range n {
			need[i] = draw(4)
			if need[i]&2 != 0 {
				cost++
			}
			if i < d {
				v[i] = int64(draw(5) - 2)
				continue
			}
			g := gate{draw(i), draw(i), draw(2) == 1}
			ops[i] = g
			v[i] = v[g.l]
			if g.sub {
				v[i] -= v[g.r]
			} else {
				v[i] += v[g.r]
			}
		}
		evaluate := func(mode MergeFlowMode) int {
			live := make([]int, n)
			for i, h := range need {
				if h == 1 {
					live[i]++
				}
			}
			for j := n - 1; j >= d; j-- {
				if live[j] == 0 {
					continue
				}
				g := ops[j]
				live[g.l]++
				if mode == FlowPositive && !g.sub {
					live[g.r]++
				}
			}
			flip := make([]bool, n)
			price := 0
			for i, x := range v {
				if i >= d {
					g := ops[i]
					a, b := g.l, g.r
					if v[a] != 0 && v[b] != 0 {
						price++
					}
					flip[i] = x != 0 && (v[a] == 0 || flip[a]) && (v[b] == 0 || (g.sub != flip[b]))
					if flip[i] && (mode == FlowImmediate || mode != FlowDeferred && live[i] > 1) {
						price++
						flip[i] = false
					}
				}
				if x != 0 && (flip[i] && need[i]&1 != 0 || !flip[i] && need[i]&2 != 0) {
					price++
				}
			}
			return price
		}
		a, b := evaluate(FlowGuarded), evaluate(FlowDeferred)
		p, e := evaluate(FlowPositive), evaluate(FlowImmediate)
		if a > cost || p > e || e > cost {
			t.Fatalf("trial %d, guarded %d deferred %d positive %d immediate %d full %d", trial, a, b, p, e, cost)
		}
		if b > cost {
			deferredBad++
		}
		if a < b {
			improved++
		} else if a > b {
			worse++
		}
	}
	// Same seeded sequence as an independent JavaScript pilot.
	if deferredBad != 2 || improved != 1311 || worse != 1323 {
		t.Fatal(deferredBad, improved, worse)
	}
}
