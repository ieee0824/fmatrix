package orbit

import "testing"

// Direct enumeration of both signed parent functions. Reject
// cycles and evaluate each pair without any discovery or bound.
type twinSmallTree struct {
	link [3]int
	cost int
}

func twinSmallTrees(n int) []twinSmallTree {
	var out []twinSmallTree
	var enum func(twinSmallTree, int)
	enum = func(f twinSmallTree, i int) {
		if i == n {
			out = append(out, f)
			return
		}
		for parent := -n; parent <= n; parent++ {
			p := max(parent, -parent)
			for p > 0 && p <= i {
				q := f.link[p-1]
				p = max(q, -q)
			}
			if p == i+1 {
				continue
			}
			child := f
			child.link[i] = parent
			if parent != 0 {
				child.cost++
			}
			enum(child, i+1)
		}
	}
	enum(twinSmallTree{}, 0)
	return out
}

func twinSmallBest(a []int64, m, n int, rs, cs []twinSmallTree) int {
	ans := 2 * m * n
	for _, r := range rs {
		var d [9]int64
		for i := range m {
			p := r.link[i]
			for j := range n {
				v := a[i*n+j]
				if p > 0 {
					v -= a[(p-1)*n+j]
				} else if p < 0 {
					v += a[(-p-1)*n+j]
				}
				d[i*n+j] = v
			}
		}
		for _, c := range cs {
			cost := r.cost + c.cost
			for i := 0; i < m && cost < ans; i++ {
				for j := range n {
					v, p := d[i*n+j], c.link[j]
					if p > 0 {
						v -= d[i*n+p-1]
					} else if p < 0 {
						v += d[i*n-p-1]
					}
					if v != 0 {
						cost += 2
					}
				}
			}
			ans = min(ans, cost)
		}
	}
	return ans
}

func twinDigits(a []int64, v int, symbols []int64) {
	for i := range a {
		a[i] = symbols[v%len(symbols)]
		v /= len(symbols)
	}
}

func twinSmallOutput(t *testing.T, p *TwinPlan, a []int64, m, n, best int) {
	t.Helper()
	u, v := p.Operations()
	rhs := []int64{1<<62 + 7, -1 << 63, -911}[:n]
	dst := make([]int64, m)
	want := twinDirect(a, rhs, m, n, 1)
	if u+v != best || p.Lower() != best || p.Mul(dst, rhs, 1, make([]int64, n)) != nil {
		t.Fatal(a, best, p)
	}
	for i, y := range want {
		if y != dst[i] {
			t.Fatal(a, dst, want)
		}
	}
}

func TestTwinExhaustive(t *testing.T) {
	for _, tc := range []struct {
		m, n                   int
		digits                 []int64
		count, tight, matching int
	}{
		{3, 3, []int64{0, 1}, 512, 488, 128},
		{2, 3, []int64{0, 1, -1}, 729, 561, 177},
		{2, 3, []int64{0, 1, 2}, 729, 633, 259},
		{2, 3, []int64{0, 1 << 62, -1 << 62, -1 << 63}, 4096, 3040, 1146},
		{3, 3, []int64{0, 1, -1}, 19683, 9387, 1035},
	} {
		m, n := tc.m, tc.n
		a := make([]int64, m*n)
		rs, cs := twinSmallTrees(m), twinSmallTrees(n)
		if len(cs) != 49 || len(rs) != map[int]int{2: 5, 3: 49}[m] {
			t.Fatal(len(rs), len(cs))
		}
		tight, matching := 0, 0
		for k := range tc.count {
			twinDigits(a, k, tc.digits)
			opt := twinSmallBest(a, m, n, rs, cs)
			lb, err := TwinLower(a, m, n)
			if err != nil || lb > opt {
				t.Fatal(a, lb, opt, err)
			}
			if lb == opt {
				tight++
			}
			p, ok, err := RecognizeTwin(a, m, n)
			if err != nil || ok != (p != nil) {
				t.Fatal(a, err)
			}
			if ok {
				matching++
				twinSmallOutput(t, p, a, m, n, opt)
			}
		}
		if tight != tc.tight || matching != tc.matching {
			t.Fatal(tc, tight, matching)
		}
		t.Log(tc.digits, tc.count, tight, matching)
	}
}
