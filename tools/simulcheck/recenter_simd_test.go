//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"math"
	"math/rand/v2"
	"testing"
)

func TestRecenterLanePacking(t *testing.T) {
	rng := rand.New(rand.NewPCG(608, 2027))
	const peak = 1<<24 - 1
	values := []int32{-peak, -reHalf, -reHalf + 1, -512, 511, 0, reHalf - 1, reHalf, peak}
	for _, h := range []int{1, 2, 3, 7, 8, 9, 15, 16, 17, 28, 32, 69, 288} {
		for _, mixed := range []bool{false, true} {
			q := (h + 1) / 2
			tags, raw := make([]float32, q), make([]float32, 2*h)
			ref := make([]uint16, h)
			for i := range tags {
				tags[i] = math.Float32frombits(reInit | reInit<<16)
			}
			for i := range ref {
				ref[i] = reInit
			}
			for step := range 32 {
				rule := reRule(rng.IntN(1025), step == 0, step%2 == 1, mixed)
				for i := range raw {
					v := values[(i+3*step)%len(values)]
					if i%7 == 1 {
						v = int32(rng.IntN(2*peak+1) - peak)
					}
					if i%7 == 3 {
						v = peak
					}
					if i%7 == 4 {
						v = -peak
					}
					raw[i] = float32(v) * scaledUnit
				}
				if step == 6 {
					raw[h/2] = float32(math.NaN())
				}
				if step == 9 || step == 31 {
					raw[h] = float32(math.Inf(-1))
				}
				want := make([]twistCode, h)
				for i := range h {
					z, ok := twistRead(raw[i], raw[h+i])
					if step == 31 {
						want[i] = twistCode(reFinal(z, ref[i], ok, rule))
					} else {
						want[i], ref[i] = reStep(z, ref[i], ok, rule)
					}
				}
				if step == 31 {
					reFinish(tags, raw, rule)
				} else {
					reUpdate(tags, raw, rule)
				}
				for i, w := range want {
					if step == 31 {
						u := twistCode{int32(math.Float32bits(raw[i])), int32(math.Float32bits(raw[h+i]))}
						if (u[0] < 0) != (w[0] < 0) || u[0] >= 0 && w != u {
							t.Fatal("finish", h, i, u, w)
						}
					} else {
						got := uint16(math.Float32bits(tags[i%q]) >> ((i / q) * 16))
						u, ok := twistRead(raw[i], raw[h+i])
						if !ok || u != w || got != ref[i] {
							t.Fatal("step", h, i, step, got, ref[i], u, w)
						}
					}
				}
			}
		}
	}
}

func TestRecenterPairMask(t *testing.T) {
	values := []float32{-1025, -1024, -1, 0, 1023, 1024, 0x1p23, 0x1p24, math.Float32frombits(0x7fc00000), reMarker, 4097}
	for n := 1; n < 41; n++ {
		for _, next := range []int{0, 1, 2048} {
			a, b, x, y := make([]float32, n), make([]float32, n), make([]float32, n), make([]float32, n)
			good := make([]int32, n)
			for i := range a {
				a[i] = values[i%len(values)]
			}
			copy(b, a)
			bad := rePairRow(a, x, y, good, next)
			want := false
			for i, z := range b {
				u, v, ok := rePairCheck(z, next)
				if next > 0 {
					if !ok {
						z = reMarker
					}
					if a[i] != z {
						t.Fatal(n, i, next, a[i], z)
					}
				} else {
					want = want || !ok
					if (good[i] != 0) != ok || ok && (x[i] != float32(u) || y[i] != float32(v)) {
						t.Fatal(n, i, z)
					}
				}
			}
			if bad != want {
				t.Fatal(n, next, bad, want)
			}
		}
	}
}

func TestRecenterProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{1, 1023, 1024, 1025, 2048, 4097, 32768} {
		const m, n = 13, 90
		r := drawTritSource(rectCase{"re-test", m, k, n, 1234}, prefixMax)
		for i := range k {
			r.a[i] = 1
			r.a[k+i] = 1
			if i >= k/2 {
				r.a[k+i] = -1
			}
			for j := range n {
				r.b[1][i*n+j] = 1
				r.b[2][i*n+j] = 0
				if j < n/5 && i < 1024 {
					r.b[2][i*n+j] = 1
				}
				r.b[3][i*n+j] = 0
				if j > 2*n/5 && i%3 == 0 {
					r.b[3][i*n+j] = 1
				}
			}
		}
		r.reference()
		g := r.reSuite()
		// Guard both sides of the output, and supply no external panel
		// to the in-place algorithms.
		buf := make([]float32, m*n+2)
		buf[0], buf[len(buf)-1] = 123456, 654321
		g.dst = buf[1 : len(buf)-1 : len(buf)-1]
		w := rowWork{dst: g.dst}
		for j := range r.b {
			for _, v := range reVariants() {
				var work []float32
				if v.mode.outside() {
					work = g.work
				}
				for i := range g.dst {
					g.dst[i] = float32(math.NaN())
				}
				s := g.run(g.dst, work, j, v.mode)
				checkPartOutput(t, r, &w, j, v.name)
				resets := 1
				if v.mode.reset() {
					resets = s.steps
				}
				if s.calls-s.adds != resets || s.peak > g.capacity(v.mode) {
					t.Fatal(v, s)
				}
				if j == 1 && k >= 1024 && s.repairs == 0 {
					t.Fatal("missing repair", k, v)
				}
			}
			g.plainProduct(j)
			checkPartOutput(t, r, &w, j, "plain")
			st := g.pairProduct(j)
			checkPartOutput(t, r, &w, j, "pairs")
			if st.calls-st.adds != 1 || j == 1 && k >= 1024 && st.repairs == 0 {
				t.Fatal(k, st)
			}
			if buf[0] != 123456 || buf[len(buf)-1] != 654321 {
				t.Fatal("guard overwritten")
			}
		}
	}
}

func TestRecenterNoAllocation(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	r := drawReProduct(rectCase{"re-alloc", 32, 1025, 80, 609})
	g := r.reSuite()
	for _, v := range reVariants() {
		if n := testing.AllocsPerRun(3, func() { g.run(g.dst, g.work, 0, v.mode) }); n != 0 {
			t.Fatal(v, n)
		}
	}
	if n := testing.AllocsPerRun(3, func() { g.pairProduct(0) }); n != 0 {
		t.Fatal("pair", n)
	}
}
