package hierarchy

import (
	"fmatrix/internal/sumcases"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMinorSearch(t *testing.T) {
	for _, o := range []Options{{Search: Minors + 1}, {MaxDepth: -2}} {
		if _, err := CompileWith([]int64{1}, 1, o); err != ErrOptions {
			t.Fatal(o, err)
		}
	}
	rng := rand.New(rand.NewPCG(129, 17))
	cases := 0
	for _, b := range []int{6, 8, 10, 12, 14, 16, 18} {
		n, m := b*b, b/2
		for h := 1; 2*h < m; h++ {
			for rep := range 4 {
				a := sample(b, h, rng)
				p, err := CompileWith(a, n, Options{Search: Minors})
				if err != nil || p.Stats().Levels != 1 || p.Stats().Corrections != 4*b*m*h {
					t.Fatal("missed", b, h, rep, p.Stats(), err)
				}
				check(t, a, p, 2, false)
				if rep == 0 {
					vote, err := CompileWith(a, n, Options{Search: Votes})
					if err != nil || vote.Stats() != p.Stats() {
						t.Fatal("disagree", vote.Stats(), p.Stats(), err)
					}
					check(t, a, vote, 1, false)
				}
				// Preserve any hints that are disjoint from the edited position.
				// Even one damaged integer must not slip past the final validation.
				a[len(a)-1]++
				p, err = CompileWith(a, n, Options{Search: Minors})
				if err != nil || p.Stats().Levels != 0 {
					t.Fatal("damaged", b, h, rep, err)
				}
				cases++
			}
		}
	}
	t.Log("minor and single-edit cases", cases)
}

func TestDepth(t *testing.T) {
	if testing.Short() {
		t.Skip("second level")
	}
	a := sumcases.HiddenHierarchy(6)
	const n = 1296
	for _, tc := range []struct{ depth, levels, ops int }{{1, 1, 98352}, {2, 2, 44784}, {0, 2, 44784}} {
		p, err := CompileWith(a, n, Options{Search: Minors, MaxDepth: tc.depth})
		if err != nil || p.Stats().Levels != tc.levels || p.Stats().Multiplies != tc.ops {
			t.Fatal(tc, p.Stats(), err)
		}
		check(t, a, p, 1, true)
	}
}

// All four reference lines match yet some other pairs have extra
// repeated ratios. A 4-by-4 rectangle then has both sides above 3.
func extraRectangle() []int64 {
	seed := uint32(1986)
	raw := make([]int64, 12*36)
	for i := range raw {
		seed = 1664525*seed + 1013904223
		raw[i] = 200003 + int64(seed%2000000)
	}
	w := func(i, j int) int64 {
		if i%3 == j%3 {
			return []int64{2, 11, 13}[j%3]
		}
		return []int64{1, 5, 7}[j%3]
	}
	for p := 1; p <= 4; p++ {
		for j := 4; j <= 5; j++ {
			for q := 1; q <= 2; q++ {
				raw[36*(6+j)+6*p+q] = int64(55*(2011+2*p)*(1021+6*j+q)) / w(j, 1)
			}
		}
	}
	a := make([]int64, 36*36)
	for x := range 36 {
		for y := range 36 {
			i, j, pq := x/6, y/6, (x%6)*6+y%6
			if i/3 == j/3 {
				a[x*36+y] = raw[36*i+pq] * w(i, j)
			} else {
				a[x*36+y] = raw[36*(6+j)+pq] * w(j, i)
			}
		}
	}
	return a
}

func TestVoteIsNotAGlobalCertificate(t *testing.T) {
	a := extraRectangle()
	copyA := slices.Clone(a)
	slices.Sort(copyA)
	if len(slices.Compact(copyA)) != len(a) {
		t.Fatal("repeated value")
	}
	p, err := CompileWith(a, 36, Options{Search: Votes})
	if err != nil || p.Stats().Levels != 1 {
		t.Fatal(err, p.Stats())
	}
	check(t, a, p, 2, false)
	for _, i := range []int{8, 9, 10} {
		for _, j := range []int{26, 31, 32} {
			if frac(a[i*36+j], a[7*36+j]) != frac(a[i*36+25], a[7*36+25]) {
				t.Fatal(i, j)
			}
		}
	}
	v := view{a, 36, false}
	all, bad := serial(36), 0
	for side := range 2 {
		for r := range 36 {
			for s := range 36 {
				if r == s {
					continue
				}
				var want []int
				g := r/18 ^ side
				if r/6 == s/6 {
					want = all[18*g:][:18]
				} else if r/18 == s/18 && r%6 == s%6 {
					want = all[18*(1-g):][:18]
				}
				if !slices.Equal(v.sweep(r, s, 3, all).heavy, want) {
					bad++
				}
			}
		}
		v = v.transpose()
	}
	if bad != 44 || len(v.sweep(7, 8, 3, all).heavy) != 22 {
		t.Fatal("counterexample", bad)
	}
}
