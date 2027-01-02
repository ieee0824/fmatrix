//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"math"
	"math/rand/v2"
	"testing"
)

func TestPrefixVectorState(t *testing.T) {
	rng := rand.New(rand.NewPCG(173, 948))
	for _, h := range []int{1, 2, 7, 16, 37, 64} {
		for _, kind := range []int{0, 1, 2} {
			mixed, shortcut := kind != 0, kind == 2
			const count = 45
			steps := make([]prefixStep, count)
			raw := make([]float32, count*2*h)
			out, stack := make([]float32, 5*h), make([]float32, 2*h)
			state := out[3*h:]
			want := make([]prefixState, h)
			for i := range want {
				want[i][0] = prefixOffset
			}
			for j := range steps {
				v := prefixChoice(600*(j+1), mixed, shortcut)
				steps[j].rule = v
				src := raw[2*h*j:][:2*h]
				for i := range h {
					var x [5]int32
					for d := range x {
						x[d] = int32(rng.IntN(17) - 8)
					}
					z := prefixEncode(x, mixed)
					src[i], src[h+i] = float32(z[0])*scaledUnit, float32(z[1])*scaledUnit
					if j == 5 && i%5 != 4 {
						src[i+(i%2)*h] = []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), 850 * scaledUnit}[i%5]
					}
					u, ok := twistRead(src[i], src[h+i])
					want[i] = want[i].update(u, ok, v)
				}
				prefixUpdate(state, src, steps[j:j+1], 2*h, j == 0)
				for i, s := range want {
					if int32(math.Float32bits(state[i])) != s[0] || int32(math.Float32bits(state[h+i])) != s[1] {
						t.Fatalf("kind %d, h %d, step %d, lane %d: got %x %x want %x", kind, h, j, i, math.Float32bits(state[i]), math.Float32bits(state[h+i]), s)
					}
				}
			}
			prefixUpdate(stack, raw, steps, 2*h, true)
			for i := range state {
				if math.Float32bits(stack[i]) != math.Float32bits(state[i]) {
					t.Fatal("stack mismatch", h, kind, i)
				}
			}
			good := make([]int32, h)
			if !prefixExpand(out, state, good, mixed) {
				t.Fatal("missing alert")
			}
			for i, s := range want {
				x, ok := s.decode(mixed)
				if ok != (good[i] != 0) {
					t.Fatal("mask", h, kind, i)
				}
				if ok {
					for j, y := range x {
						if out[j*h+i] != float32(y) {
							t.Fatal("output alias", h, kind, i, x)
						}
					}
				}
			}
		}
	}
}

func TestPrefixProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("requires Accelerate")
	}
	defer single.Start()()
	var repairs int
	for index, k := range []int{1, 1023, 2047, 2305, 4096, 8192, 16384, 32768} {
		n := 5 * (index + 2)
		r := drawTritProduct(rectCase{"test", 3, k, n, uint64(337 + index)}, prefixMax)
		for i := range k {
			r.a[i] = 1
			r.a[k+i] = 0
			for j := range n {
				r.b[0][i*n+j] = 1
				r.b[1][i*n+j] = int8(1 - 2*(i%2))
				// A large early subtotal can be hidden by later cancellation.
				r.b[2][i*n+j] = int8(1 - 2*(2*i/k))
				if j >= n/5 {
					r.b[2][i*n+j] = 0
				}
			}
		}
		r.reference()
		w := r.partWork()
		for _, mixed := range []bool{false, true} {
			p := r.prefixInputs(mixed)
			for _, shortcut := range []bool{false, true} {
				if !mixed && shortcut {
					continue
				}
				for _, fixed := range []bool{false, true} {
					for _, stack := range []bool{false, true} {
						v := p.plan(r.a, fixed, shortcut, stack)
						for j := range r.b {
							for i := range w.dst {
								w.dst[i] = float32(math.NaN())
							}
							repairs += v.run(w, j)
							checkPartOutput(t, r, w, j, "prefix")
						}
					}
				}
			}
		}
	}
	if repairs == 0 {
		t.Fatal("no retries")
	}
}
