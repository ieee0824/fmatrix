package scanbound

import (
	"math/bits"
	"testing"
)

func verifyPlan(t *testing.T, rows []Step, packed bool, extra int, want int64) {
	t.Helper()
	plan := Solve(rows, packed, extra)
	n, cost := 0, int64(0)
	for _, s := range plan.Spans {
		if s.Lo != n || s.Lo > s.Root || s.Root > s.Hi || s.Hi >= len(rows) {
			t.Fatal("bad partition", s)
		}
		n = s.Hi + 1
		cost += int64(rows[s.Root].Degree)
		if packed {
			cost += 2 + int64(n-s.Lo)
		}
		if s.Lo < s.Root && s.Root < s.Hi {
			if extra < 0 {
				t.Fatal("unexpected interior")
			}
			cost += int64(extra)
		}
		for _, r := range rows[s.Lo+1 : n] {
			cost += int64(r.Add) + int64(r.Drop)
			if packed && (r.Add >= 256 || r.Drop >= 256 || r.Add == 255 && r.Drop == 255) {
				cost += 2
			}
		}
	}
	if n != len(rows) || cost != want || cost != plan.Cost {
		t.Fatal("cost", rows, packed, extra, plan, cost, want)
	}
}

// Compare to all cuts and all initial rows, including cases where the
// compact count word collides with the reserved 0xffff marker.
func TestIntervalSolve(t *testing.T) {
	for _, scale := range []int{1, 255, 256} {
		for mask := 0; mask < 1<<15; mask++ {
			var rows [5]Step
			var degree, drop [5]int
			last := 0
			for i := range rows {
				s := (mask >> (3 * i)) & 7
				degree[i] = bits.OnesCount(uint(s)) * scale
				if i > 0 {
					drop[i] = bits.OnesCount(uint(last&^s)) * scale
					rows[i].Drop = uint16(drop[i])
					rows[i].Add = uint16(bits.OnesCount(uint(s&^last)) * scale)
				}
				rows[i].Degree = uint16(degree[i])
				last = s
			}
			for _, p := range []int{0, 1, 3} {
				end, free := packedOracle(degree[:], drop[:], p)
				verifyPlan(t, rows[:], true, p, free)
				if p == 0 {
					verifyPlan(t, rows[:], true, Endpoints, end)
				}
			}
			if scale != 1 {
				continue
			}
			for _, s := range []int{Endpoints, 0, 1, 2} {
				best := int64(1 << 60)
				for cuts := 0; cuts < 16; cuts++ {
					v, l := 0, 0
					for i, r := range rows {
						if i > l {
							v += int(r.Drop + r.Add)
						}
						if i == 4 || cuts&(1<<i) != 0 {
							root := min(degree[l], degree[i])
							for j := l + 1; s >= 0 && j < i; j++ {
								root = min(root, degree[j]+s)
							}
							v += root
							l = i + 1
						}
					}
					best = min(best, int64(v))
				}
				verifyPlan(t, rows[:], false, s, best)
			}
		}
	}
}

func TestIntervalBoundaries(t *testing.T) {
	verifyPlan(t, nil, true, Endpoints, 0)
	rows := []Step{{Degree: 2}, {Degree: 1, Drop: 1}, {Degree: 2, Add: 1}}
	verifyPlan(t, rows, false, Endpoints, 4)
	verifyPlan(t, rows, false, 0, 3)
	verifyPlan(t, rows, false, 1, 4)
	verifyPlan(t, []Step{{Degree: 65535}, {Drop: 65535, Add: 65535, Degree: 65535}}, true, 0, 131076)
	for _, bad := range [][]Step{{{Add: 1}}, {{}, {Degree: 2, Add: 1}}, {{}, {Drop: 1, Add: 1}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted inconsistent counts", bad)
				}
			}()
			Solve(bad, true, 0)
		}()
	}
}
