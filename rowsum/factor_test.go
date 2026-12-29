package rowsum

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func masksOf(a relation) []int {
	v := make([]int, a.rows)
	for _, e := range a.edges {
		v[e.row] |= 1 << e.col
	}
	return v
}

// Return, by row, the sets of cells lying on at least one induced
// domino and those lying on a square. Enumerate ordered centre rows,
// then their two end rows and all choices of the three columns.
func affected(a relation) (bad, squares []int, d int) {
	rows := masksOf(a)
	bad = make([]int, a.rows)
	squares = make([]int, a.rows)
	for y, r := range rows {
		for i, u := range rows {
			if i == y {
				continue
			}
			x := r & u
			if x&(x-1) == 0 {
				continue
			}
			squares[y] |= x
			for j := i + 1; j < len(rows); j++ {
				if j == y {
					continue
				}
				z := r & rows[j]
				b, l, h := x&z, x&^z, z&^x
				if b == 0 || l == 0 || h == 0 {
					continue
				}
				d += bits.OnesCount(uint(b)) * bits.OnesCount(uint(l)) * bits.OnesCount(uint(h))
				bad[y] |= x | z
				bad[i] |= x
				bad[j] |= z
			}
		}
	}
	return
}

func weight(ms []int) int {
	v := 0
	for _, r := range ms {
		v += bits.OnesCount(uint(r))
	}
	return v
}

func TestDominoKernel(t *testing.T) {
	o := allFour()
	var changed, empty, remaining, exact, steps int
	for v := range 1 << 16 {
		rows := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		want := o.cost(rows)
		a := fromMasks(rows, 4)
		b := a
		bad, _, d := affected(a)
		gap := func(ms []int) int {
			r, _ := squareRank4(ms)
			val := r + o.cost(ms)
			for _, x := range ms {
				val -= max(0, bits.OnesCount(uint(x))-1)
			}
			return val
		}
		if gap(rows) != gap(bad) {
			t.Fatal("small deletion gap", rows, bad)
		}
		var left int64 = 1 << 25
		for {
			next, done := factorOne(b, &left)
			nb, sq, nd := affected(next)
			if weight(nb) > weight(bad) || nd > d || len(next.edges) > len(b.edges) {
				t.Fatal("increased kernel", v, b, next)
			}
			if done {
				if weight(nb) != weight(sq) {
					t.Fatal("unaccounted square", v, b, bad, sq)
				}
				if weight(sq) == 0 {
					empty++
				}
				remaining += weight(sq)
				break
			}
			delta := len(b.edges) - len(next.edges) + 1
			if cellRank(b)-cellRank(next) != delta {
				t.Fatal("rank drop", v, delta, b, next)
			}
			if next.rows == b.rows || next.rows-a.rows > len(a.edges) {
				t.Fatal("no progress", v, left)
			}
			b, bad, d = next, nb, nd
			steps++
		}
		if b.rows != a.rows {
			changed++
		}
		budget := int64(1 << 25)
		c := unfactor(solve(b, &budget, &Stats{}), 4, 4)
		checkCircuit(t, c, 4, rows, want)
		if len(c.sums) == want && c.lower == want {
			exact++
		}
	}
	t.Log("changed", changed, "steps", steps, "square-free", empty, "square cells left", remaining, "certified", exact)
}

func TestPartialFactor(t *testing.T) {
	rng := rand.New(rand.NewPCG(8502, 20261229))
	dp := make(requirements)
	for trial := 0; trial < 1500; trial++ {
		rows := make([]int, 1+rng.IntN(10))
		var targets uint32
		for i := range rows {
			rows[i] = rng.IntN(32)
			targets |= need(rows[i])
		}
		a := fromMasks(rows, 5)
		rng.Shuffle(len(a.edges), func(i, j int) { a.edges[i], a.edges[j] = a.edges[j], a.edges[i] })
		left := int64(rng.IntN(1000))
		b, complete := factor(a, &left)
		if left < 0 {
			t.Fatal("budget")
		}
		if b.cols >= bits.UintSize {
			t.Skip("wide test mask")
		}
		before, _, d := affected(a)
		after, sq, e := affected(b)
		if weight(after) > weight(before) || e > d || complete && weight(sq) != weight(after) {
			t.Fatal(a, b)
		}
		budget := int64(1 << 24)
		c := unfactor(solve(b, &budget, &Stats{}), a.rows, a.cols)
		checkCircuit(t, c, 5, rows, dp.cost(targets))
	}
}
