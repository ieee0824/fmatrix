package rowsum

import (
	"math/rand/v2"
	"testing"
)

// Replay chosen pairs using a dense, freshly recomputed support count.
// Check the maximum and every tie against the unconsumed cells.
func replay(t *testing.T, rows []int, c circuit, hit hitCounts) {
	t.Helper()
	masks := append([]int(nil), rows...)
	use := make([]int, c.inputs+len(c.sums)+1)
	for _, q := range c.sums {
		use[q.a]++
		use[q.b]++
	}
	for _, q := range c.out {
		use[q]++
	}
	count := func(pair int) int {
		n := 0
		for _, r := range masks {
			if r&pair == pair {
				n++
			}
		}
		return n
	}
	best := func() int {
		b := 0
		for x := range c.inputs {
			for y := range x {
				b = max(b, count(1<<x|1<<y))
			}
		}
		return b
	}
	var actual hitCounts
	for i, q := range c.sums {
		f := use[c.inputs+1+i]
		if f < 2 {
			continue
		}
		if q.a == 0 || q.b == 0 || int(q.a) > c.inputs || int(q.b) > c.inputs || q.a == q.b {
			t.Fatal("non-pair")
		}
		p := 1<<(q.a-1) | 1<<(q.b-1)
		if f != count(p) || f != best() {
			t.Fatal(masks, p, f, count(p), best())
		}
		for i, r := range masks {
			if r&p == p {
				masks[i] &^= p
			}
		}
		for j := 2; j <= min(f, 5); j++ {
			actual[j-2] += 2 * int64(f)
		}
	}
	if best() >= 2 || hit != actual {
		t.Fatal(rows, masks, hit, actual)
	}
}

func checkGreedy(t *testing.T, rows []int, k, want int) (int, int) {
	t.Helper()
	g := fromMasks(rows, k)
	r := neighbours{offset: make([]int, len(rows)+1)}
	for _, e := range g.edges {
		r.offset[e.row+1]++
		r.to = append(r.to, e.col)
	}
	direct := len(g.edges)
	for i := range rows {
		if r.offset[i+1] > 0 {
			direct--
		}
		r.offset[i+1] += r.offset[i]
	}
	c, hit := greedy(r, k)
	replay(t, rows, c, hit)
	checkCircuit(t, c, k, rows, want)
	s, v := direct-want, direct-len(c.sums)
	a, b, d, e := int(hit[0]), int(hit[1]), int(hit[2]), int(hit[3])
	if s > a+b || 48*s > 95*a || 3*s > 5*a+3*e || 15*s > 25*a+12*d || 1639*s > 9120*v {
		t.Fatal("hit bound", rows, c, hit, s, v)
	}
	return v, s
}

func TestPairGuarantee(t *testing.T) {
	o := allFour()
	var count, exact int
	for v := range 1 << 16 {
		rows := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		p, s := checkGreedy(t, rows, 4, o.cost(rows))
		if s > 0 {
			count++
			if p == s {
				exact++
			}
		}
	}
	for set := range len(o.best) {
		var rows []int
		for r, b := range o.bit {
			if set&b != 0 {
				rows = append(rows, r)
			}
		}
		checkGreedy(t, rows, 4, o.cost(rows))
	}
	// AB chosen first can block AC, BD, AE, BF all at once. The
	// six distinct outputs require at least six gates and attain it.
	if v, s := checkGreedy(t, []int{15, 51, 5, 10, 17, 34}, 6, 6); v != 1 || s != 4 {
		t.Fatal(v, s)
	}
	t.Log("4x4 positive savings", count, "greedy optimal", exact)
	dp := make(requirements)
	rng := rand.New(rand.NewPCG(85, 219))
	for trial := 0; trial < 1600; trial++ {
		rows := make([]int, 2+rng.IntN(18))
		var s uint32
		for i := range rows {
			rows[i] = rng.IntN(32)
			s |= need(rows[i])
		}
		checkGreedy(t, rows, 5, dp.cost(s))
	}
}
