package blockstar

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"testing"
)

func TestDenseDistinct(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 9002))
	for _, b := range []int{4, 8, 12, 16, 32} {
		n := b * b
		a := sumcases.Cross(b)
		seen := map[int64]bool{}
		for i, x := range a {
			if x <= 0 || seen[x] || (x&1 == 1) != (i/n == i%n) {
				t.Fatal("family", b, i, x)
			}
			seen[x] = true
		}
		g, err := Decompose(a, n, n, b, b, Extract{Scale: true})
		if err != nil || len(g.Blocks) != n || len(g.Patterns) != b*n {
			t.Fatal(b, len(g.Patterns), err)
		}
		for _, rule := range []Rule{Mixed, RowsOnly, ColsOnly, Separate, PerKind, Degree, Peel} {
			p, s, err := g.Compile(Options{Rule: rule})
			calls := b * (b + 1) / 2
			if rule == Mixed || rule == Degree || rule == Peel {
				calls = 2 * b
			}
			if rule == PerKind {
				calls = b * b / 2
			}
			if rule == Separate {
				calls = n
			}
			adds := calls*b*(b-1) + b*(n-b)
			if err != nil || s.Applications() != calls || s.KernelMultiplies != uint64(calls*n) ||
				s.ScaleMultiplies != uint64(n*b) || s.Additions != uint64(adds) ||
				s.Cost != uint64(calls*n+n*b+adds) {
				t.Fatal(err, b, rule, s, calls, adds)
			}
			if b <= 16 || rule == Mixed {
				check(t, rng, g, p, a)
			}
			if rule == Mixed {
				t.Log("n", n, "products", calls, "one-sided", b*(b+1)/2,
					"multiply", s.KernelMultiplies+s.ScaleMultiplies, "add", s.Additions,
					"retained bytes", p.RetainedBytes(), "work words", p.WorkLen(1))
			}
		}
	}
}

func TestSeparatingDegree(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 9302))
	for _, in := range [][2]int{{3, 12}, {4, 60}, {5, 60}, {6, 420}} {
		d, k := in[0], in[1]
		z := 0
		for j := 2; j <= d+1; j++ {
			z += k / j
		}
		tile := 2
		if d > 5 {
			tile = 1
		}
		a, m := sumcases.Layers(d, k, tile)
		g, err := Decompose(a, m, m, tile, tile, Extract{Scale: true})
		if err != nil || len(g.Blocks) != 2*d*k || len(g.Patterns) != tile*tile {
			t.Fatal(in, err)
		}
		for _, x := range []struct {
			rule Rule
			n    int
		}{{Mixed, 2 * k}, {Peel, 2 * z}, {PerKind, z + k}, {RowsOnly, z + k}, {ColsOnly, z + k}, {Degree, -1}} {
			p, s, err := g.Compile(Options{Rule: x.rule})
			if err != nil || x.n >= 0 && s.Applications() != x.n || x.rule == Degree && s.Applications() <= 2*k {
				t.Fatal(in, x, s, err)
			}
			if d <= 4 {
				check(t, rng, g, p, a)
			}
			t.Log("layers", d, k, x.rule, s.Applications())
		}
	}
}

func TestConnectedLayers(t *testing.T) {
	for _, in := range [][2]int{{3, 12}, {4, 60}, {5, 60}, {6, 420}} {
		d, k := in[0], in[1]
		a, m := sumcases.JoinedLayers(d, 1)
		z := m - k
		g, err := Decompose(a, m, m, 1, 1, Extract{Scale: true})
		if err != nil || len(g.Blocks) != 2*d*k-1 || len(g.Patterns) != 1 {
			t.Fatal(in, err)
		}
		seen := make([]bool, 2*m)
		seen[0] = true
		for change := true; change; {
			change = false
			for _, e := range g.Blocks {
				if seen[e.Row] != seen[m+e.Col] {
					seen[e.Row], seen[m+e.Col], change = true, true, true
				}
			}
		}
		for j, v := range seen {
			if !v {
				t.Fatal("disconnected", in, j)
			}
		}
		for _, x := range []struct {
			rule Rule
			want int
		}{{Mixed, 2 * k}, {Peel, 2*z + 1}, {PerKind, k + z}, {Degree, -1}} {
			_, s, err := g.Compile(Options{Rule: x.rule})
			if err != nil || x.want >= 0 && s.Applications() != x.want || x.rule == Degree && s.Applications() <= 2*k {
				t.Fatal(in, x, s, err)
			}
			t.Log("joined", d, k, x.rule, s.Applications())
		}
	}
}
