package coindex

import (
	"math/rand/v2"
	"testing"
)

// Independent row-loop constants for 1..16 tables, including the two
// special dispatchers and the two fall-through cases.
var allA32Jump = [...]int{0, 2, 4, 6, 8, 10, 12, 12, 27, 3, 5, 7, 9, 11, 13, 13, 25}

func TestA32Partitions(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 132))
	ids := []byte{12, 4, 3, 7, 2, 10, 0, 1, 8, 14, 15, 6, 9, 5, 11, 13, 16}
	var refinements, partial int
	for trial := range 10 {
		m := 2200 + trial*401
		data := make([]byte, m*3)
		for i := range m {
			x := rng.IntN(160)
			if i < 280+trial*80 {
				x = rng.IntN(1 << 17)
			}
			data[i], data[m+i], data[2*m+i] = byte(x), byte(x>>8), byte(x>>16)
		}
		g := hotCheckAll(t, data, m, ids)
		charge := func(i, j int) int { return hotErrors(g[voteIndex(i, j)]) * (13 + 17*((trial+3*j+i)%6)) }
		clean, best := 1<<30, 1<<30
		bestMask, few := 0, 17
		for mask := range 1 << (len(ids) - 1) {
			total, start, n, patch := 0, 0, 0, 0
			for j := 1; j <= len(ids); j++ {
				if j < len(ids) && mask>>(j-1)&1 == 0 {
					continue
				}
				q := int(g[voteIndex(start, j)] & 1023)
				if q == 0 {
					n = 0
					break
				}
				bytes := (j - start + 7) / 8
				total += [...]int{0, 510, 930, 1348}[bytes] + (12*bytes+1)*min(q, 256)
				patch += charge(start, j)
				n++
				start = j
			}
			if n == 0 || n > 16 {
				continue
			}
			total += (10+6*n)*m + allA32Jump[n]
			if patch == 0 {
				clean = min(clean, total)
			} else {
				total += patch + 65
			}
			// The largest unequal cut, read from the right, determines ties.
			if total < best || total == best && n < few {
				best, few, bestMask = total, n, mask
			}
		}
		plain, ok := PlanA32(data, m, ids, 0, nil)
		if !ok || plain.Fee != clean || plain.Lower != clean || plain.Evaluated != 0 {
			t.Fatal("clean", trial, plain, clean)
		}
		low, high := 0, clean
		for _, budget := range []int{1, 2, 4, 0} {
			seen := map[Interval]bool{}
			plan, ok := PlanA32(data, m, ids, budget, func(p Interval) int {
				if seen[p] || p.Q <= 256 || p.Q != int(g[voteIndex(p.Start, p.End)]&1023) {
					t.Fatal("query", p)
				}
				seen[p] = true
				return charge(p.Start, p.End)
			})
			if !ok || plan.Lower < low || plan.Lower > best || plan.Fee < best || plan.Fee > high || plan.Evaluated != len(seen) || budget > 0 && plan.Rounds > budget {
				t.Fatal("budget", trial, budget, plan, best, low, high)
			}
			mask := 0
			for j, p := range plan.Parts[:plan.Count] {
				if plan.Support[j] != int(g[voteIndex(p.Start, p.End)]&1023) || p.Q != min(256, plan.Support[j]) || plan.Repair[j] != charge(p.Start, p.End) {
					t.Fatal("report", plan)
				}
				if j > 0 {
					mask |= 1 << (p.Start - 1)
				}
			}
			if budget == 0 && (plan.Fee != best || plan.Lower != best || mask != bestMask || plan.Count != few) {
				t.Fatal("certificate", trial, plan, best, bestMask)
			}
			low, high = plan.Lower, plan.Fee
			refinements += plan.Evaluated
			if high > low {
				partial++
			}
		}
	}
	if refinements == 0 || partial == 0 {
		t.Fatal("idle fixture", refinements, partial)
	}
}

func TestA32Limits(t *testing.T) {
	for i, v := range allA32Jump[1:] {
		if a32Scan(0, i+1) != v {
			t.Fatal("jump", i+1)
		}
	}
	for _, cols := range [][]byte{nil, {0, 0}, {8}, {255}, make([]byte, 129)} {
		if _, ok := PlanA32([]byte{1}, 1, cols, 0, nil); ok {
			t.Fatal(cols)
		}
	}
	for _, m := range []int{0, -1, 2, 16385} {
		if _, ok := PlanA32([]byte{1}, m, []byte{0}, 0, nil); ok {
			t.Fatal(m)
		}
	}
	if _, ok := PlanA32([]byte{1}, 1, []byte{0}, -1, nil); ok {
		t.Fatal("negative budget")
	}
	const m = 16384
	ids := make([]byte, 128)
	data := make([]byte, m*16)
	for j := range ids {
		ids[j] = byte(j)
		for i := range m {
			data[(j/8)*m+i] |= byte(i>>(j%9)&1) << (j % 8)
		}
	}
	for _, cost := range []int{-1, 0, 1 << 30} {
		if _, ok := PlanA32(data, m, ids, 1, func(Interval) int { return cost }); ok {
			t.Fatal("bad cost", cost)
		}
	}
	plain, ok := PlanA32(data, m, ids, 0, nil)
	if !ok || plain.Count != 16 || plain.Fee >= a32Limit {
		t.Fatal(plain)
	}
	saturated := 0
	plan, ok := PlanA32(data, m, ids, 2, func(p Interval) int {
		cost := 17 * (m - 256) * (p.End - p.Start)
		if cost > a32Limit {
			saturated++
		}
		return cost
	})
	if !ok || saturated == 0 || plan.Fee != plain.Fee || plan.Lower > plain.Fee {
		t.Fatal("saturation", saturated, plan)
	}
}
