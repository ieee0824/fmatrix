package roworder

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Enumerate permutations of the original rows, including empties and
// duplicates. For a given permutation each restart is an independent choice.
func brute(v []int) int64 {
	best := int64(1 << 60)
	var walk func(int, int, int64)
	walk = func(used, prev int, cost int64) {
		if cost >= best {
			return
		}
		if used == (1<<len(v))-1 {
			best = cost
			return
		}
		for i, x := range v {
			if used>>i&1 == 0 {
				walk(used|1<<i, x, cost+int64(min(bits.OnesCount(uint(x)), bits.OnesCount(uint(prev^x)))))
			}
		}
	}
	walk(0, 0, 0)
	return best
}

func costOf(t *testing.T, v []int, p Plan) {
	t.Helper()
	var cost int64
	seen, prev := 0, 0
	for j, s := range p.Visits {
		if seen>>s.Row&1 == 1 || j == 0 && !s.Start {
			t.Fatal("illegal visits", s)
		}
		seen |= 1 << s.Row
		if s.Start {
			prev = 0
		}
		cost += int64(bits.OnesCount(uint(prev ^ v[s.Row])))
		prev = v[s.Row]
	}
	if seen != (1<<len(v))-1 || cost != p.Reads {
		t.Fatalf("wrong cover: %v %v cost=%v", v, p, cost)
	}
}

func checkOrder(t *testing.T, v []int) {
	t.Helper()
	rows := maskRows(v)
	g := Build(rows)
	actual := brute(v)
	fixed := Fixed(rows, nil, false)
	costOf(t, v, fixed)
	p := g.Optimize(rows, 12, 0)
	costOf(t, v, p.Plan)
	if p.Plan.Reads < actual || p.Priced > p.Lower || p.Tree > p.Priced || p.Assignment > p.Lower || p.Lower > actual || p.Plan.Reads > min(p.Original, p.Greedy, p.Cut, p.Forward) {
		t.Fatalf("bad bracket on %v: %+v optimum=%v", v, p, actual)
	}
	// The cycle-cut algorithm loses at most half the optimum savings.
	var total int64
	for _, r := range rows {
		total += int64(len(r))
	}
	if 2*p.Cut > total+actual {
		t.Fatal("cycle cut", p, v)
	}
	if p.Lower != p.Plan.Reads {
		q := g.Optimize(rows, 0, 12)
		costOf(t, v, q.Plan)
		if q.Plan.Reads != actual || q.Lower != actual || q.Exact != q.Components {
			t.Fatalf("bad exact %+v on %v, want %d", q, v, actual)
		}
	}
}

func TestOrder(t *testing.T) {
	checkOrder(t, nil)
	for x := 0; x < 1<<15; x++ {
		checkOrder(t, []int{x & 7, x >> 3 & 7, x >> 6 & 7, x >> 9 & 7, x >> 12 & 7})
	}
	r := rand.New(rand.NewPCG(944, 376))
	for j := 0; j < 1400; j++ {
		v := make([]int, 1+r.IntN(8))
		for i := range v {
			v[i] = r.IntN(128)
		}
		checkOrder(t, v)
	}
}

func TestAssignment(t *testing.T) {
	r := rand.New(rand.NewPCG(434, 330))
	for j := 0; j < 1000; j++ {
		v := make([]int, 1+r.IntN(8))
		for i := range v {
			v[i] = r.IntN(32)
		}
		g := Build(maskRows(v))
		m := g.model()
		for _, f := range []bool{false, true} {
			assign, c := m.assignment(f)
			var exact func(int, int) int64
			exact = func(i, used int) int64 {
				if i == len(v) || i == len(m.degree) {
					return 0
				}
				best := exact(i+1, used)
				for _, a := range m.adj[i] {
					if used>>a.to&1 == 0 && (!f || i < a.to) {
						best = max(best, int64(a.gain)+exact(i+1, used|1<<a.to))
					}
				}
				return best
			}
			if want := m.total - exact(0, 0); c != want {
				t.Fatalf("assignment %v cost %d want %d on %v", assign, c, want, v)
			}
		}
	}
}
