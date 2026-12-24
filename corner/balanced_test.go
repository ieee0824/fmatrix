package corner

import (
	"math/rand/v2"
	"testing"
)

func checkBackward(t *testing.T, a, b []linkedInterval, tie bool) (parents, optional, odd, steps int) {
	for i, x := range a {
		first, last := -1, -1
		for j, y := range b {
			if x.containsStart(y.from, tie) {
				if first < 0 {
					first = j
				}
				last = j
			}
		}
		if first < 0 {
			continue
		}
		parents++
		flag, d := backwardScore(a, b, i, first, tie)
		if old := scoreCenter(a, b, i, last, tie); flag != old.optional || flag && d != 0 {
			t.Fatal("classification", a, b, i, first, last, d)
		}
		if flag {
			optional++
		}
		odd += d & 1
		steps += d
	}
	return
}

func TestBalancedIdentity(t *testing.T) {
	var count, centers, single, odds int
	for k, q := 1, 3; k <= 6; k, q = k+1, 3*q {
		data := make([][]int32, q)
		links := make([][]linkedInterval, q)
		for i := range data {
			data[i] = make([]int32, k)
			for v, j := i, 0; j < k; j, v = j+1, v/3 {
				data[i][j] = int32(v%3) - 1
			}
			links[i] = linkedSignal(data[i])
		}
		for i, l := range links {
			for j, r := range links {
				x, n, o, u := checkBackward(t, l, r, true)
				y, p, q, v := checkBackward(t, r, l, false)
				h, a, b, _ := overlapMatrix(data[i], data[j])
				rank := smallRank(h, a, b)
				if u+v != n+p || n+p+o+q != 2*(x+y-rank) || o+q+n+p > x+y {
					t.Fatal(i, j, k, x, y, n, p, o, q, u, v, rank)
				}
				count++
				centers += x + y
				single += n + p
				odds += o + q
			}
		}
	}
	if count != 597870 || centers != 1245564 || single != 152572 || odds != 121180 {
		t.Fatal(count, centers, single, odds)
	}
}

func TestBalancedTickets(t *testing.T) {
	r := rand.New(rand.NewPCG(2552, 94321))
	var total uint64
	for trial := range 650 {
		m, n, k := 1+r.IntN(8), 1+r.IntN(7), 1+r.IntN(15)
		u, v := make([]int32, m*k), make([]int32, n*k)
		for _, src := range [][]int32{u, v} {
			for i := range src {
				src[i] = int32(r.IntN(3) - 1)
			}
		}
		a, _ := Pack(u, m, k)
		b, _ := Pack(v, k, n)
		s, err := BalancedRank(a, b, 100000, nil)
		other, e := StratifiedRank(a, b, 100000, nil)
		if err != nil || e != nil || !s.Census || s.Estimate() != other.Estimate() || s.Optional != other.Optional ||
			s.OddFollowers != other.OddHeads || s.OddHeads != 0 || s.Steps != uint64(s.Optional) || s.Optional+s.OddFollowers > s.Draws {
			t.Fatal(trial, s, other, err, e)
		}
		x, xe := levels(timeOrder(a.data, k), m, k)
		y, ye := levels(b.data, n, k)
		for dir := range 2 {
			want := make(map[[2]int]bool)
			for i, xi := range x {
				seen := make(map[int32]bool)
				for j, yj := range y {
					if (yj.from > xi.from || dir == 0 && yj.from == xi.from) && yj.from < xi.to && !seen[yj.owner] {
						seen[yj.owner] = true
						want[[2]int{i, j}] = true
					}
				}
			}
			count := uint64(len(want))
			stream := ticketStream{count: count, population: count}
			stream.advance()
			selectFirst(x, xe, y, dir == 0, make([]int, max(m, n)), make(latestTree, len(x)), &stream, 0, func(i, j int) {
				if !want[[2]int{i, j}] {
					t.Fatal("duplicate or wrong ticket", i, j)
				}
				delete(want, [2]int{i, j})
			})
			if len(want) != 0 || stream.done != count {
				t.Fatal(trial, len(want), stream.done)
			}
			total += count
			x, y, xe, ye = y, x, ye, xe
		}
	}
	if total != 35435 {
		t.Fatal(total)
	}
}

// Changing the order of centers can turn a constant within-stratum
// score into a nonconstant one. Enumerate all 6^3 independent draws.
func TestBalancedStratumRegression(t *testing.T) {
	a, _ := Pack([]int32{1, 2, 0, 3, 1, 2, 0, 3}, 1, 8)
	b, _ := Pack([]int32{1, 1, 2, 2, 1, 1, 2, 2}, 8, 1)
	for which, fn := range []func(*Matrix, *Matrix, int, func(uint64) uint64) (RankSample, error){StratifiedRank, BalancedRank} {
		var sum, squares int
		for n := range 216 {
			code := n
			i := 0
			s, err := fn(a, b, 3, func(h uint64) uint64 {
				if h != 6 {
					t.Fatal(h)
				}
				u := code % 6
				code /= 6
				i++
				return uint64(u)
			})
			if err != nil || i != 3 {
				t.Fatal(s, err, i)
			}
			rank := 6 - s.Optional - s.OddHeads - s.OddFollowers
			sum += rank
			squares += (rank - 4) * (rank - 4)
		}
		if sum != 4*216 || squares != which*108 {
			t.Fatal(which, sum, squares)
		}
		// Independent pairs of seeds; the bound here checks reproducibility,
		// not the mathematical identity above.
		var observed int
		for i := range 8192 {
			r := rand.New(rand.NewPCG(uint64(i), 22436))
			s, err := fn(a, b, 3, r.Uint64N)
			if err != nil {
				t.Fatal(err)
			}
			d := 6 - s.Optional - s.OddHeads - s.OddFollowers - 4
			observed += d * d
		}
		t.Logf("design %d: exact variance %.6f, observed MSE %.6f", which, float64(squares)/216, float64(observed)/8192)
		if observed < which*3800 || observed > which*4400 {
			t.Fatal(which, observed)
		}
	}
	if _, err := BalancedRank(a, b, 2, func(h uint64) uint64 { return h }); err != ErrSample {
		t.Fatal(err)
	}
	if _, err := BalancedRank(a, b, 2, nil); err != ErrSample {
		t.Fatal(err)
	}
	if _, err := BalancedRank(a, b, 0, nil); err != ErrSample {
		t.Fatal(err)
	}
}
