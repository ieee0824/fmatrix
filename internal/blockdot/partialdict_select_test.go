//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"testing"
)

// Reference solver allows either carry state on every row. It does not
// use constant runs or the two-bit lookahead of the production planner.
func TestPartialEventsMinimum(t *testing.T) {
	for m := 1; m <= 16; m++ {
		for mask := 0; mask < 1<<m; mask++ {
			var rows [16]uint16
			var event [16]int
			carryCost := [2]int{0, m + 1}
			count := 0
			for i := range m {
				bit := mask >> i & 1
				if bit == 1 {
					rows[count] = uint16(i)
					count++
				}
				a, b := carryCost[0], carryCost[1]
				carryCost = [2]int{min(a, b+1) + bit, min(b, a+1) + 1 - bit}
			}
			n := partialEvents(rows[:count], m, func(i int, kind uint16) {
				if event[i] != 0 {
					t.Fatal("multiple updates", i)
				}
				event[i] = 1 + int(kind>>14)
			})
			if n != min(carryCost[0], carryCost[1]) || n != partialEvents(rows[:count], m, nil) {
				t.Fatal("event count", m, mask, n, carryCost)
			}
			carry := 0
			for i, code := range event[:m] {
				extra := 0
				switch code {
				case 1:
					carry++
				case 2:
					extra++
				case 3:
					carry--
				case 4:
					extra--
				}
				if carry < 0 || carry > 1 || carry+extra != mask>>i&1 {
					t.Fatal("wrong active classes", m, mask, i)
				}
			}
		}
	}
}

// Exhaustive choice of classes, including all-vs-mixed and small ID caps.
func TestPartialSelection(t *testing.T) {
	rng := rand.New(rand.NewPCG(892, 1728))
	for trial := range 2048 {
		m, n := 1+rng.IntN(40), 1+rng.IntN(11)
		cap := rng.IntN(n + 1)
		cs := make([]incidenceClass, n)
		for i := range cs {
			for j := range m {
				if rng.IntN(3) == 0 {
					cs[i].rows = append(cs[i].rows, uint16(j))
				}
			}
			if len(cs[i].rows) == 0 {
				cs[i].rows = []uint16{0}
			}
			cs[i].slots = make([]uint16, 1+rng.IntN(16))
		}
		direct := 0
		events := make([]int, n)
		for i, c := range cs {
			direct += len(c.rows) * len(c.slots)
			events[i] = partialEvents(c.rows, m, nil)
		}
		cost := func(mask int) int {
			refs, v := 0, 0
			for i, c := range cs {
				if mask>>i&1 != 0 {
					refs++
					v += len(c.slots) + 2*(1+events[i])
				} else {
					v += len(c.rows) * len(c.slots)
				}
			}
			if refs > cap {
				return direct + 1
			}
			if refs != 0 && refs < n {
				v += 4 * m
			}
			return v
		}
		best := direct
		for mask := 1; mask < 1<<n; mask++ {
			best = min(best, cost(mask))
		}
		chosen, gain := selectPartial(cs, m, cap)
		mask := 0
		for i, yes := range chosen {
			if yes {
				mask |= 1 << i
			}
		}
		if best != cost(mask) || gain != direct-best {
			t.Fatal(trial, cap, best, direct, gain, cost(mask))
		}
	}
}
