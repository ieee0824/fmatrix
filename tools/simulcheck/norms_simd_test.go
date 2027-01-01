//go:build goexperiment.simd

package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func TestNormsProvisional(t *testing.T) {
	rng := rand.New(rand.NewPCG(603, 602))
	const h = 67
	var valid, invalid int
	for _, k := range []int{2560, 4096, 5376, 8192} {
		for _, wider := range []bool{false, true} {
			v := normChoice(k, wider)
			p := &normPlan{h: h, v: v, good: make([]int32, h)}
			input := make([][]float32, v.parts)
			for i := range input {
				input[i] = make([]float32, 2*h)
			}
			out := make([]float32, 5*h)
			for trial := range 120 {
				// Arbitrary words may not represent dots with a small given support.
				// Keep the test acceptance band inside the centered interval.
				weight := v.digit.q/2 + rng.IntN(v.digit.q/2+1)
				var expected [h][5]int
				var score, largest [h]int
				var unsafeAdd [h]bool
				var total [h][2]int
				for idx, part := range input {
					for col := range h {
						var z [2]int
						for j := range 2 {
							z[j] = rng.IntN(1<<25-1) - (1<<24 - 1)
							if trial%3 == 0 {
								z[j] = (1 - 2*(trial%2)) * (1<<24 - 1 - rng.IntN(1024))
							}
							if trial%3 == 1 {
								z[j] = rng.IntN(201) - 100
							}
							part[j*h+col] = float32(z[j]) * scaledUnit
							total[col][j] += z[j]
							if oddAbs(total[col][j]) >= 1<<24 {
								unsafeAdd[col] = true
							}
						}
						x, _ := v.part(z[0], z[1], 0)
						for i := range 3 {
							score[col] += x[i] * x[i]
							largest[col] = max(largest[col], oddAbs(x[i]))
						}
						for i, y := range x {
							expected[col][i] += y
						}
					}
					part[idx] = float32(math.Inf(1))
					part[h+idx+3] = float32(math.NaN())
				}
				for n, f := range []func(*normPlan, []float32, [][]float32, int) bool{splitNormFive, splitNormRecoded, splitNormRaw, splitNormEach} {
					mode := normMode(n)
					lim := v.limit(weight, mode)
					if !f(p, out, input, lim) {
						t.Fatal("expected nonfinite")
					}
					for col, flag := range p.good {
						if flag == 0 {
							invalid++
							continue
						}
						if col < v.parts || col >= 3 && col < 3+v.parts {
							t.Fatal("nonfinite accepted")
						}
						if mode == normEach && largest[col] >= lim || mode != normEach && score[col] >= lim || mode == normRaw && unsafeAdd[col] {
							t.Fatal("unsafe acceptance", k, v, mode, weight, col, lim, score[col], largest[col])
						}
						for i, x := range expected[col] {
							if out[i*h+col] != float32(x) {
								t.Fatal("candidate", v, mode, col, expected[col], i, out[i*h+col])
							}
						}
						valid++
					}
				}
			}
		}
	}
	if valid == 0 || invalid == 0 {
		t.Fatal(valid, invalid)
	}
	t.Log("provisional accepted, rejected", valid, invalid)
}

func TestNormsProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	var bad, repaired, recovered int
	for i, k := range []int{1, 511, 2731, 2732, 4096, 5376, 5463, 8192} {
		r := drawParts(rectCase{"energy", 5, k, 5 * (i*3 + 2), uint64(i + 603)})
		for j := range k {
			r.a[j] = 1
			r.a[k+j] = 0
			if j < 215 {
				r.a[k+j] = 1
			}
			for col := range r.n {
				r.b[0][j*r.n+col] = 1
				r.b[1][j*r.n+col] = int8(1 - 2*(j%2))
				r.b[2][j*r.n+col] = 0
				if col < r.n/5 && j < 215 {
					r.b[2][j*r.n+col] = 1
				}
			}
		}
		r.reference()
		w := r.partWork()
		for _, wider := range []bool{false, true} {
			for _, rows := range []int{r.m, 2} {
				p := r.normPlan(wider, rows)
				for j := range r.b {
					for _, mode := range []normMode{normFive, normRecoded, normRaw, normEach} {
						for i := range w.dst {
							w.dst[i] = 9999
						}
						st := p.run(w, j, mode)
						checkPartOutput(t, r, w, j, "norms")
						bad += st.bad
						repaired += st.repairs
						recovered += st.recovered
					}
				}
			}
		}
	}
	if bad == 0 || repaired == 0 || recovered == 0 {
		t.Fatal(bad, repaired, recovered)
	}
	t.Log("lost, recalculated, recovered", bad, repaired, recovered)
}

func TestNormsStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_NORMS") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("norms-work,case,seed,m,k,n,right,method,peak,sections,q,base,macs,extra_macs,packed_scalars,backup_bytes,raw_scalars,alerts,bad,recovered,repairs")
	probed := map[[4]int]bool{}
	for _, tc := range normsCases() {
		r := drawParts(tc)
		w := r.partWork()
		p, b, tile := r.normPlan(false, r.m), r.normPlan(true, r.m), r.normPlan(false, twistTile)
		old := r.twistPlan(false)
		peak := 0
		for _, rows := range []int{r.m, twistTile} {
			for _, part := range p.parts {
				peak = max(peak, part.peak)
				key := [4]int{rows, part.end - part.begin, 2 * p.h, r.k}
				if !probed[key] {
					checkPartKernel(t, key[0], key[1], key[2], key[3])
					probed[key] = true
				}
			}
		}
		for j := range r.b {
			for idx, name := range []string{"norms", "rawsum", "five", "each", "wider", "tiles", "twist"} {
				for i := range w.dst {
					w.dst[i] = 9999
				}
				d := p
				if idx == 4 {
					d = b
				} else if idx == 5 {
					d = tile
				}
				var st normStats
				q, l := d.v.digit.q, d.v.base
				if idx == 6 {
					q, l = twistBase, twistBase
					v := old.run(w, j, r.m, false, false)
					st = normStats{v.alerts, v.bad, v.recovered, v.dots, v.macs}
				} else {
					mode := []normMode{normRecoded, normRaw, normFive, normEach, normRecoded, normRecoded}[idx]
					if mode == normRaw {
						l = q
					} else if mode != normRecoded {
						l = 0
					}
					st = d.run(w, j, mode)
				}
				checkPartOutput(t, r, w, j, name)
				terms := int64(2*d.h) * int64(r.k) * int64(r.m)
				fmt.Printf("norms-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, peak, len(d.parts), q, l, terms, st.extra, len(d.packed[j]), len(d.code[j]), len(d.raw), st.alerts, st.bad, st.recovered, st.repairs)
			}
		}
		runtime.GC()
	}
}
