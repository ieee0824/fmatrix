package factorgrid

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestMergeRunsExhaustive(t *testing.T) {
	rows := make([]int, 6)
	for m, cases := 1, 5; m <= len(rows); m, cases = m+1, cases*5 {
		for c := range cases {
			v := c
			for i := range m {
				rows[i], v = v%5, v/5
			}
			old := m + 1
			for _, price := range []int{0, 1, 2, 4, 8} {
				runs, h := chooseRuns(rows[:m], price)
				var best runPrefix
				best.score = -1 << 62
				var walk func(int, int, runPrefix)
				walk = func(i, last int, q runPrefix) {
					if i == m {
						if q.better(best) {
							best = q
						}
						return
					}
					l, u := 1, rows[i]
					if u == 0 {
						l, u = 0, 1
					}
					for k := l; k <= u; k++ {
						x := q
						if last != k {
							x.score -= int64(price)
							x.runs++
						}
						if k > 0 {
							x.score += int64(k - 1)
							x.expanded += k - 1
						} else {
							x.score++
						}
						walk(i+1, k, x)
					}
				}
				walk(0, -1, runPrefix{})
				if h.better(best) || best.better(h) || h.runs != len(runs) || len(runs) > old {
					t.Fatalf("cost %d %v: %v %v %v", price, rows[:m], runs, h, best)
				}
				old = len(runs)
				var q runPrefix
				i, last := 0, -1
				for _, r := range runs {
					k := int(r.arity)
					if k == last || int(r.end) > m || int(r.end) <= i {
						t.Fatal(rows, runs)
					}
					q.score -= int64(price)
					q.runs++
					for ; i < int(r.end); i++ {
						if k < 0 || k > max(1, rows[i]) || k == 0 && rows[i] != 0 {
							t.Fatal(rows, runs)
						}
						if k > 0 {
							q.expanded += k - 1
							q.score += int64(k - 1)
						} else {
							q.score++
						}
					}
					last = k
				}
				if i != m || q.better(h) || h.better(q) {
					t.Fatal("trace", rows, runs, h, q)
				}
			}
		}
	}
}

func TestMergeRunPartial(t *testing.T) {
	// Independent supports with 4,2,3 terms. Expanding a single
	// gate of each sum keeps every row at width two for one header.
	a := make([]int64, 3*9)
	for i := range 9 {
		r := 0
		if i >= 4 {
			r = 1
		}
		if i >= 6 {
			r = 2
		}
		a[r*9+i] = 1
	}
	p, e := CompileMerge(a, 3, 9, MergeOptions{Mode: MergeBalanced})
	if e != nil {
		t.Fatal(e)
	}
	q, z, e := p.RunTape(0, 4)
	if e != nil || z.Price != 4 || z.Widest != 2 || z.Expanded != 3 || z.Runs != 1 || z.Cost != 16 || z.Skipped != 0 || z.Trials != 9 {
		t.Fatal(z, e)
	}
	alt, e := p.Tape(MergeRunTape)
	if e != nil || !reflect.DeepEqual(q, alt) {
		t.Fatal("default")
	}
	checkArithmetic(t, a, 3, 9, rand.New(rand.NewPCG(123, 53)), q)
	for _, b := range [][2]int{{-1, 4}, {1, -2}, {0, linearMax + 1}} {
		if _, _, e := p.RunTape(b[0], b[1]); e != ErrShape {
			t.Fatal(b, e)
		}
	}
	if _, e := (*MergeTree)(nil).Tape(MergeRunTape); e != ErrShape {
		t.Fatal(e)
	}
	if _, _, e := new(MergeTree).RunTape(0, 3); e != ErrShape {
		t.Fatal(e)
	}
}

func TestMergeRunsMap(t *testing.T) {
	rng := rand.New(rand.NewPCG(313, 9174))
	for i := range 112 {
		m, n := 1+rng.IntN(11), 1+rng.IntN(20)
		if i%4 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for j := range a {
			switch i % 7 {
			case 0:
			case 1:
				a[j] = 1
			case 2:
				a[j] = int64(rng.Uint64())
			case 3:
				if j/n%3 == 0 {
					a[j] = int64(rng.IntN(5) - 2)
				}
			default:
				a[j] = int64(rng.IntN(2))
			}
		}
		for _, tr := range []bool{false, true} {
			p, e := CompileMerge(a, m, n, MergeOptions{Mode: MergeMode(0), ByRows: tr})
			if e != nil {
				t.Fatal(e)
			}
			for _, limit := range []int{1, 2, 3, 4, 0} {
				var prev int
				for _, price := range []int{0, 1, 4, 100000} {
					q, z, e := p.RunTape(limit, price)
					if e != nil {
						t.Fatal(e)
					}
					g := q.Layout()
					d, r := p.program.adds, len(p.program.out)
					if g.Mode != MergeRunTape || g.Named+z.Expanded != d || g.References+z.Expanded+z.Skipped != 2*d+r ||
						g.Headers != 0 || g.Runs != z.Runs || z.Runs < 1 || z.Trials > d+2*r || z.Trials < r ||
						z.Cost != int64(g.References+z.Runs*price) || limit > 0 && z.Widest > limit || price > 0 && prev < z.Runs ||
						q.Stats().Additions != p.Stats().Additions || q.TransposeStats().Additions != p.TransposeStats().Additions ||
						q.Stats().Multiplies != p.Stats().Multiplies || q.RetainedBytes() < uint64(q.Stats().IndexBytes) {
						t.Fatal(i, tr, limit, price, g, z)
					}
					prev = z.Runs
					checkArithmetic(t, a, m, n, rng, q)
					checkTapePanel(t, a, m, n, q, rng)
				}
			}
		}
	}
}

func TestMergeRunWide(t *testing.T) {
	const n = 65536
	e := []MergeTerm{{0, 2, -1}, {0, n - 1, 5}, {1, 8, 1}, {1, 7, 1}}
	a := make([]int64, 2*n)
	for _, v := range e {
		a[v.Row*n+v.Col] = v.Value
	}
	p, err := CompileMergeSparse(e, 2, n, MergeOptions{Mode: MergeGuarded})
	if err != nil {
		t.Fatal(err)
	}
	q, z, err := p.RunTape(0, 4)
	if err != nil || z.Runs != 1 || z.Widest != 2 || q.Layout().IndexBits != 32 {
		t.Fatal(z, err)
	}
	checkTapePanel(t, a, 2, n, q, rand.New(rand.NewPCG(7123, 456)))
}
