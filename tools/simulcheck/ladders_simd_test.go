//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func checkLaddersAnswer(t *testing.T, r *rowData, w *rowWork, p *ladderPlan, j int, one, full bool) ladderStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	for i := range p.good {
		p.good[i] = 0
	}
	for i := range p.scratch {
		p.scratch[i] = 9999
	}
	s := p.run(w, j, one, full)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("ladder", p.v, r.m, r.k, r.n, j, i, one, full, x, w.dst[i], s)
		}
	}
	v := p.v
	if s.fallback != (p.peak >= v.q) || s.rows > s.groups || s.broken > s.groups || s.bad < s.broken || s.bad > v.m*s.broken ||
		s.dots < 2*s.bad+s.broken || s.dots > (2*v.m+1)*s.groups || full && s.dots != (2*v.m+1)*s.groups {
		t.Fatal(s)
	}
	if !s.fallback {
		if p.codes[j].size() != (v.m-1)*r.k*p.h || len(p.packed[j]) != v.m*r.k*p.h {
			t.Fatal("backup volume", v)
		}
		for row := range r.k {
			for col := range p.h {
				idx := p.codes[j].index(row*p.h + col)
				var x [7]int
				for i := range 2*v.m + 1 {
					x[i] = int(r.b[j][row*r.n+i*p.h+col])
					if x[i] != int(ladderTrits[idx][i]) {
						t.Fatal("backup", idx, x, i)
					}
				}
				z := v.encode(x)
				for i := range v.m {
					if p.packed[j][(v.m*row+i)*p.h+col]*scaledBack != float32(z[i]) {
						t.Fatal("packed", x, z)
					}
				}
			}
		}
	}
	return s
}

func TestLaddersProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(8712, 921))
	failed, uncertain, missing, accepted := 0, 0, 0, 0
	for _, m := range []int{2, 3} {
		for trial := range 33 {
			h := 1 + rng.IntN(51)
			k := []int{1, 1536, 2048, 2560, 2895, 1295, 1296, 1727, 1728, 2743, 2744}[trial%11]
			n, rows := (2*m+1)*h, 1+rng.IntN(12)
			if trial%6 == 1 {
				rows = 1
			}
			r := longCase{rectCase{"ladders", rows, k, n, uint64(180332 + trial)}, "uniform"}.draw()
			if trial >= 11 {
				for i := range r.a {
					r.a[i] = int8(1 - 2*((i/k)%2))
					if trial >= 22 && i%k >= ladderChoice(k, m, false).q-1 {
						r.a[i] = 0
					}
				}
				for j, b := range r.b {
					for i := range b {
						d := (i % n) / h
						a := int8(1 - 2*((i%n+j)%2))
						if j == 1 && i/n >= k/2 {
							a = -a
						}
						if j == 2 && d > m || j == 3 && d != 0 && d != 2*m {
							a = 0
						}
						b[i] = a
					}
				}
				r.reference()
			}
			_, w := r.longWork()
			for _, loose := range []bool{true, false} {
				p := r.laddersPlan(m, loose)
				for j := range r.b {
					for _, one := range []bool{false, true} {
						if m == 3 && one {
							continue
						}
						s := checkLaddersAnswer(t, r, w, p, j, one, false)
						if s.fallback {
							failed++
							continue
						}
						all := checkLaddersAnswer(t, r, w, p, j, one, true)
						if s.groups != all.groups || s.bad != all.bad || s.dots > all.dots {
							t.Fatal(s, all)
						}
						uncertain += s.groups - s.broken
						missing += s.bad
						accepted += rows*h - s.groups
					}
				}
			}
		}
	}
	if min(failed, uncertain, missing, accepted) == 0 {
		t.Fatal(failed, uncertain, missing, accepted)
	}
	t.Log("fallback, uncertain, nonfinite, accepted", failed, uncertain, missing, accepted)
}

func TestLaddersStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_LADDERS") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("ladders-work,case,seed,m,k,n,right,method,channels,q,g,peak,macs,pair_macs,packed_scalars,backup_bytes,scratch_bytes,rows,groups,bad,broken,dots,fallback,tree_min,tree_max,dots_upper,fallback_upper")
	type risk struct{ root, amb, fail float64 }
	cache := map[[3]int]risk{}
	for _, tc := range laddersCases() {
		r := longCase{tc, "uniform"}.draw()
		_, w := r.longWork()
		standard := r.laddersPlan(2, false)
		loose := r.laddersPlan(2, true)
		cube := r.laddersPlan(3, false)
		checkScaledKernel(t, r.m, r.k, 2*standard.h)
		checkScaledKernel(t, r.m, r.k, 3*cube.h)
		for j := range r.b {
			var prev ladderStats
			for i, name := range []string{"ladders", "one", "full", "loose", "cube"} {
				p := []*ladderPlan{standard, standard, standard, loose, cube}[i]
				s := checkLaddersAnswer(t, r, w, p, j, i == 1, i == 2)
				if i == 1 && s != prev {
					t.Fatal(s, prev)
				}
				prev = s
				v := p.v
				key := [3]int{r.k, v.m, v.g}
				a, ok := cache[key]
				if !ok {
					a.root = scaledRootProbability(r.k, v.q, v.g, 1<<24)
					a.amb, a.fail = ladderTails(r.k, v.q, i == 3)
					cache[key] = a
				}
				groups := float64(r.m * p.h)
				limit := float64(v.m) * groups * a.root
				direct := 6*limit + float64(v.m+1)*groups*a.amb
				if i == 2 {
					direct = -1
				}
				terms := int64(r.m) * int64(r.k) * int64(r.n)
				work := terms * int64(v.m) / int64(2*v.m+1)
				if s.fallback {
					work = terms
				}
				fmt.Printf("ladders-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%.9g,%.9g,%.9g,%.9g\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.m, v.q, v.g, p.peak, work, terms/2, len(p.packed[j]), p.codes[j].size(), 4*(len(p.good)+len(p.scratch)),
					s.rows, s.groups, s.bad, s.broken, s.dots, s.fallback, limit, 2*limit, direct, min(1, float64(r.m)*a.fail))
			}
		}
		runtime.GC()
	}
}
