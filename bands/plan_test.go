package bands

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func actual(a []int8, k int, c Cost, lo, hi int) (int, int64) {
	cols := 0
	for j := range k {
		for r := lo; r < hi; r++ {
			if a[r*k+j] != 0 {
				cols++
				break
			}
		}
	}
	w := (cols + c.Width - 1) / c.Width
	return w, c.Open + int64(w)*(c.Gather+c.Cell*int64(hi-lo))
}

// Break ties from the last segment backwards. This is independent of
// the recurrence and retains no data across partitions.
func brute(a []int8, m, k int, c Cost) ([]Segment, int64) {
	var best []Segment
	var price int64
	cur := make([]Segment, 0, m)
	for b := range 1 << (m - 1) {
		cur = cur[:0]
		var total int64
		lo := 0
		for i := 1; i <= m; i++ {
			if i < m && b&(1<<(i-1)) == 0 {
				continue
			}
			w, v := actual(a, k, c, lo, i)
			cur = append(cur, Segment{i, w})
			total += v
			lo = i
		}
		prefer := best == nil || total < price
		if !prefer && total == price {
			for x, y := len(cur)-1, len(best)-1; x >= 0 && y >= 0; x, y = x-1, y-1 {
				if cur[x].End != best[y].End {
					prefer = cur[x].End < best[y].End
					break
				}
				if cur[x].Blocks != best[y].Blocks {
					prefer = cur[x].Blocks < best[y].Blocks
					break
				}
			}
			if len(cur) < len(best) && slices.Equal(cur, best[len(best)-len(cur):]) {
				prefer = true
			}
		}
		if prefer {
			best = append(best[:0], cur...)
			price = total
		}
	}
	return best, price
}

func verify(t *testing.T, a []int8, m, k int, c Cost) {
	t.Helper()
	got, d, err := Partition(a, m, k, c)
	want, p := brute(a, m, k, c)
	if err != nil || !slices.Equal(got, want) || d != p {
		t.Fatalf("%d×%d %v %v: got (%v,%d,%v), want (%v,%d)", m, k, a, c, got, d, err, want, p)
	}
}

func TestPartitionAllCuts(t *testing.T) {
	for _, shape := range [][2]int{{1, 1}, {3, 4}, {4, 3}, {6, 2}, {8, 1}} {
		m, k := shape[0], shape[1]
		a := make([]int8, m*k)
		for b := range 1 << (m * k) {
			for i := range a {
				a[i] = int8((b >> i) & 1)
			}
			for _, c := range []Cost{{1, 0, 0, 1}, {1, 1, 3, 4}, {2, 4, 3, 2}, {3, 2, 0, 1}, {7, 3, 2, 9}, {2, 0, 0, 0}} {
				verify(t, a, m, k, c)
			}
		}
	}
}

func TestPartitionWide(t *testing.T) {
	r := rand.New(rand.NewPCG(1409, 95004))
	for range 700 {
		m, k := 1+r.IntN(10), 1+r.IntN(220)
		a := make([]int8, m*k)
		for i := range a {
			if r.IntN(12) == 0 {
				a[i] = int8(r.Uint32())
			}
		}
		c := Cost{1 + r.IntN(75), r.Int64N(300), r.Int64N(300), r.Int64N(300)}
		verify(t, a, m, k, c)
	}
}

func TestArguments(t *testing.T) {
	for _, c := range []Cost{{0, 0, 0, 0}, {1, -1, 0, 0}, {1, 0, -1, 0}, {1, 0, 0, -1},
		{1, math.MaxInt64, 0, 0}, {1, 0, math.MaxInt64 / 3, 0}, {1, 0, 0, math.MaxInt64/4 + 1}} {
		if _, _, err := Partition(make([]int8, 4), 2, 2, c); err == nil {
			t.Fatal(c)
		}
	}
	if _, _, err := Partition([]int8{1}, 2, 1, Cost{Width: 1}); err != ErrShape {
		t.Fatal("shape")
	}
	got, cost, err := Partition([]int8{-128}, 1, 1, Cost{math.MaxInt, 0, 0, math.MaxInt64})
	if err != nil || cost != math.MaxInt64 || !slices.Equal(got, []Segment{{1, 1}}) {
		t.Fatal(got, cost, err)
	}
}
