//go:build goexperiment.simd

package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

// Check the actual stride and section length, including the short last
// panel. A compact A in this test would select a different SGEMM shape.
func checkPartKernel(t *testing.T, m, k, n, lda int) {
	t.Helper()
	if k < 4 || lda < k {
		t.Fatal(k, lda)
	}
	a := make([]float32, m*lda)
	b := make([]float32, k*n)
	dst := make([]float32, m*n)
	for i := range a {
		if i%lda < k {
			a[i] = float32(1 - 2*((i/lda)%2))
		} else {
			a[i] = float32(math.NaN())
		}
	}
	for i := range dst {
		dst[i] = float32(math.Inf(-1))
	}
	const peak = 1<<24 - 1
	for j := range n {
		switch j % 5 {
		case 0:
			b[j] = peak * scaledUnit
		case 1:
			b[j] = peak * scaledUnit
			b[(k-1)*n+j] = scaledUnit
		case 2:
			b[j] = -peak * scaledUnit
			b[(k-1)*n+j] = -scaledUnit
		case 3:
			for i := range k {
				b[i*n+j] = scaledUnit
			}
		case 4:
			b[j] = -peak * scaledUnit
			b[(k-1)*n+j] = scaledUnit
		}
	}
	single.SGEMM(dst, a, b, m, k, n, lda)
	for i, y := range dst {
		kind, sign := i%n%5, 1-2*((i/n)%2)
		if kind == 1 || kind == 2 {
			if !math.IsInf(float64(y), sign*(3-2*kind)) {
				t.Fatal("overflow", i, y)
			}
		} else if y != float32(sign*[5]int{peak, 0, 0, k, -peak + 1}[kind])*scaledUnit {
			t.Fatal("partial product", i, y)
		}
	}
}

func checkPartOutput(t *testing.T, r *rowData, w *rowWork, j int, name string) {
	t.Helper()
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatalf("%s m=%d k=%d n=%d right=%d offset=%d got %g want %d", name, r.m, r.k, r.n, j, i, w.dst[i], x)
		}
	}
}

func TestTwistFiniteAndMasks(t *testing.T) {
	for _, chain := range []bool{true, false} {
		const h = 37
		p := twistPlan{h: h, chain: chain, good: make([]int32, h)}
		x := make([]float32, 5*h)
		src := [][]float32{make([]float32, 2*h), make([]float32, 2*h), make([]float32, 2*h)}
		for _, f := range []func(*twistPlan, []float32, [][]float32) bool{splitTwist, splitTwistEager} {
			for j := range src {
				for _, v := range []float32{float32(math.Inf(-1)), float32(math.Inf(1)), float32(math.NaN()), 128 * scaledUnit, -129 * scaledUnit} {
					for _, lane := range []int{0, 3, h - 1, h, h + 3, 2*h - 1} {
						src[j][lane] = v
						if !f(&p, x, src) {
							t.Fatal("unreported", j, v, lane)
						}
						for i, z := range p.good {
							if (z == 0) != (i == lane%h) {
								t.Fatal("wrong lane", i, z, lane)
							}
						}
						src[j][lane] = 0
					}
				}
			}
		}
	}
}

func TestTwistProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	totals := twistStats{}
	var fallback int
	for index, k := range []int{1, 511, 2047, 2560, 2731, 2732, 4096, 5376, 5463, 8192} {
		r := drawParts(rectCase{"test", 3, k, 10 * (index%5 + 1), uint64(99 + index)})
		for j := range r.b[0] {
			r.b[0][j] = 1
			r.b[1][j] = int8(1 - 2*((j/r.n)%2))
			// With k=511 both leading rows give x=128. The narrow
			// mask rejects it, the wider check must recover it.
			if k == 511 {
				r.b[2][j] = 0
				if j/r.n < 128 && j%r.n < r.n/5 {
					r.b[2][j] = 1
				}
			}
			if j < k {
				r.a[j] = 1
				r.a[k+j] = 0
				if j < min(1900, k) {
					r.a[k+j] = 1
				}
			}
		}
		r.reference()
		w := r.partWork()
		pairs := r.partPairs(w)
		for _, screen := range []bool{false, true} {
			for j := range r.b {
				st := pairs.run(w, j, screen)
				checkPartOutput(t, r, w, j, "pair")
				if st.fallback {
					fallback++
				}
			}
		}
		for _, chain := range []bool{false, true} {
			p := r.twistPlan(chain)
			for j := range r.b {
				for _, mode := range []int{0, 1, 2, 3} {
					for i := range w.dst {
						w.dst[i] = 9999
					}
					block := r.m
					if mode == 2 {
						block = 2
					}
					s := p.run(w, j, block, mode == 1, mode == 3)
					checkPartOutput(t, r, w, j, "twist")
					totals.alerts += s.alerts
					totals.bad += s.bad
					totals.recovered += s.recovered
					if k == 511 && j == 2 && mode != 3 && (s.recovered < 2*p.h || s.dots != 0) {
						t.Fatal("128 should pass the second check", chain, mode, s)
					}
					totals.dots += s.dots
				}
			}
		}
		runtime.GC()
	}
	if totals.bad == 0 || totals.recovered == 0 || totals.dots == 0 || fallback == 0 {
		t.Fatal(totals, fallback)
	}
	t.Log(totals, fallback)
}

func TestTwistStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_TWIST") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("twist-work,case,seed,m,k,n,right,method,peak,sections,blocks,macs,extra_macs,packed_scalars,backup_bytes,raw_scalars,alerts,bad,recovered,dots,fallback")
	probed := map[[4]int]bool{}
	for _, tc := range twistCases() {
		r := drawParts(tc)
		w := r.partWork()
		pairs := r.partPairs(w)
		p, c := r.twistPlan(false), r.twistPlan(true)
		for _, rows := range []int{r.m, twistTile} {
			for _, v := range p.parts {
				key := [4]int{rows, v.end - v.begin, 2 * p.h, r.k}
				if !probed[key] {
					checkPartKernel(t, key[0], key[1], key[2], key[3])
					probed[key] = true
				}
			}
		}
		for j := range r.b {
			var base twistStats
			for _, name := range []string{"pair", "screen", "twist", "eager", "plain", "tiles", "direct"} {
				for i := range w.dst {
					w.dst[i] = 9999
				}
				var st twistStats
				parts := p.parts
				rows := r.m
				width, backup := 2*p.h, len(p.code[j])
				if name == "tiles" {
					rows = twistTile
				}
				switch name {
				case "pair", "screen":
					st = pairs.run(w, j, name == "screen")
					parts = pairs.simple
					if !st.fallback && name == "screen" {
						parts = pairs.screen
					}
					width, backup = r.n/2, 0
				case "plain":
					st = c.run(w, j, rows, false, false)
				default:
					st = p.run(w, j, rows, name == "eager", name == "direct")
					if name == "twist" {
						base = st
					}
					if name == "eager" && st != base {
						t.Fatal("eager", st, base)
					}
				}
				checkPartOutput(t, r, w, j, name)
				peak := 0
				for _, part := range parts {
					peak = max(peak, part.peak)
				}
				scratch := rows * width * len(parts)
				if backup == 0 {
					scratch = r.m * width
				}
				terms := int64(width) * int64(r.k) * int64(r.m)
				fmt.Printf("twist-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, peak, st.sections, st.blocks, terms, st.macs, width*r.k, backup, scratch, st.alerts, st.bad, st.recovered, st.dots, st.fallback)
			}
		}
		runtime.GC()
	}
}
