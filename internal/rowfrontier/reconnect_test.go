package rowfrontier

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"fmatrix/internal/roworder"
)

// Try every orientation of every permutation of the pieces. Restarts are
// optimized directly per adjacent pair of rows, using independent costs.
func enumerateCuts(rows [][]uint16, plan roworder.Plan, cuts []int) int64 {
	n := len(rows)
	transition := make([][]int64, n+1)
	for i := range n + 1 {
		transition[i] = make([]int64, n)
		for j, b := range rows {
			v := int64(len(b))
			if i < n {
				v = min(v, step(rows[i], b, false).Reads)
			}
			transition[i][j] = v
		}
	}
	borders := append([]int{0}, cuts...)
	borders = append(borders, n)
	best := int64(math.MaxInt64)
	var walk func(int, int, int64)
	walk = func(mask, last int, cost int64) {
		if mask == 0 {
			best = min(best, cost)
			return
		}
		for j := range len(cuts) + 1 {
			if mask>>j&1 == 0 {
				continue
			}
			for _, dir := range []int{1, -1} {
				u, v := borders[j], borders[j+1]-1
				if dir < 0 {
					u, v = v, u
				}
				value, prev := cost, last
				for i := u; ; i += dir {
					row := plan.Visits[i].Row
					value += transition[prev][row]
					prev = row
					if i == v {
						break
					}
				}
				walk(mask^1<<j, prev, value)
			}
		}
	}
	walk(1<<(len(cuts)+1)-1, n, 0)
	return best
}

func TestReconnectAllArrangements(t *testing.T) {
	rng := rand.New(rand.NewPCG(377, 20261226))
	for trial := range 250 {
		n := 2 + rng.IntN(11)
		rows := make([][]uint16, n)
		for i := range rows {
			for j := range 12 {
				if rng.IntN(3) == 0 {
					rows[i] = append(rows[i], uint16(j))
				}
			}
		}
		if trial%3 == 0 {
			rows[0] = nil
			rows[1] = rows[n-1]
		}
		initial := roworder.Fixed(rows, rng.Perm(n), false)
		var total int64
		for _, row := range rows {
			total += int64(len(row))
		}
		k := 1 + rng.IntN(min(6, n))
		s := newReconnect(rows, k, uint64(trial))
		s.visit(initial)
		cuts := rng.Perm(n - 1)[:k-1]
		for i := range cuts {
			cuts[i]++
		}
		slices.Sort(cuts)
		for _, points := range [][]int{cuts, s.guidedCuts(k - 1)} {
			want := enumerateCuts(rows, initial, points)
			got := s.solve(points, total)
			if value := Count(rows, got); value.Reads != want || got.Reads > initial.Reads {
				t.Fatalf("trial %d cuts %v: got %+v want %d, old %d", trial, points, got, want, initial.Reads)
			}
		}
	}
}

func TestReconnectBudget(t *testing.T) {
	rows := [][]uint16{{0, 1}, {4, 5, 6}, {0, 1, 2}, {4, 5, 7}, nil, {0, 1, 2}, {6, 7}, {3, 4}, {4, 7}}
	p := roworder.Fixed(rows, nil, false)
	for _, guided := range []bool{false, true} {
		x := Reconnect(rows, p, Cost{}, 9, guided, 47)
		if !reflect.DeepEqual(x, Reconnect(rows, p, Cost{}, 9, guided, 47)) ||
			x.Attempts != 9 || x.Certified || x.Accepted < 1 || x.Plan.Reads >= p.Reads {
			t.Fatalf("unexpected outcome %+v", x)
		}
		if y := Reconnect(rows, x.Plan, x.Cost, 9, guided, 47); !y.Certified || y.Attempts != 0 {
			t.Fatal("ran after success")
		}
	}
	mustReject(t, func() { Reconnect(nil, roworder.Plan{}, Cost{}, -1, true, 0) })
	mustReject(t, func() { newReconnect(rows, 9, 1) })
	mustReject(t, func() { newReconnect(rows, 3, 1).partition([]int{4, 2}) })
}
