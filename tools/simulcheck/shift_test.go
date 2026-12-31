package main

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestShiftBoundary(t *testing.T) {
	for _, c := range []struct {
		a, u, b, v int
		want       route
	}{
		{85, 85, 85, 85, direct},
		{86, 86, 86, 86, checked},
		{127, 127, 127, 127, checked},
		{128, 127, 127, 128, checked},  // upper bound 383
		{128, 127, 128, 127, ordinary}, // 128 does not fit a signed byte
		{127, 128, 127, 128, ordinary}, // exceeds 24-bit exact range
		{128, 128, 128, 128, ordinary},
	} {
		if got := shiftRoute(c.a, c.u, c.b, c.v); got != c.want {
			t.Fatal(c, got)
		}
	}
	// Cover every permitted low and middle coefficient, including
	// both sides of the one-bit test, with high values of both signs.
	var lo, hi [1]int32
	var x [1]float32
	var pos, col [1]signs
	pos[0].present = [2]uint64{^uint64(0), ^uint64(0)}
	for _, h := range []int{-127, -1, 0, 1, 127} {
		col[0] = signs{}
		for k := 0; k < h || k < -h; k++ {
			col[0].present[k/64] |= 1 << uint(k%64)
		}
		if h < 0 {
			col[0].neg = col[0].present
		}
		for m := -383; m <= 383; m++ {
			for l := -127; l <= 127; l++ {
				z := (h << 17) + (m << 8) + l
				x[0] = float32(z)
				if int(x[0]) != z {
					t.Fatal("inexact", z)
				}
				repaired := readChecked(lo[:], hi[:], x[:], pos[:], col[:], 1)
				if int(lo[0]) != l || int(hi[0]) != h || (repaired == 1) != (m < -128 || m >= 128) {
					t.Fatal(l, m, h, lo, hi, repaired)
				}
				if m >= -255 && m <= 255 {
					readDirect(lo[:], hi[:], x[:])
					if int(lo[0]) != l || int(hi[0]) != h {
						t.Fatal("direct", l, m, h, lo, hi)
					}
				}
			}
		}
	}
}

func TestShiftDots(t *testing.T) {
	// Uniform draws and biased inputs with either sign of carry.
	// Compare against exact independent dots without any BLAS dependency.
	r := rand.New(rand.NewPCG(555, 420))
	for n := 65; n <= 128; n++ {
		var a, b, u, v [128]int8
		for repeat := range 100 {
			var lo, hi [1]int32
			var p [1]float32
			var l, h, sum int
			var s [4]int
			var us, vs [1]signs
			for k := range n {
				for j, w := range []*int8{&a[k], &u[k], &b[k], &v[k]} {
					*w = int8(r.IntN(3)) - 1
					if repeat%2 == 0 && r.IntN(10) != 0 {
						*w = 1
						if repeat%4 == 0 && j >= 2 {
							*w = -1
						}
					}
					if *w != 0 {
						s[j]++
					}
				}
				for j, sg := range []*signs{&us[0], &vs[0]} {
					w := [2]int8{u[k], v[k]}[j]
					mask := uint64(1) << uint(k%64)
					if w != 0 {
						sg.present[k/64] |= mask
					}
					if w < 0 {
						sg.neg[k/64] |= mask
					}
				}
				l += int(a[k]) * int(b[k])
				h += int(u[k]) * int(v[k])
				x, y := int(a[k])+256*int(u[k]), int(b[k])+512*int(v[k])
				sum += x * y
				p[0] += float32(x) * float32(y)
			}
			switch shiftRoute(s[0], s[1], s[2], s[3]) {
			case ordinary:
				continue
			case direct:
				readDirect(lo[:], hi[:], p[:])
			case checked:
				readChecked(lo[:], hi[:], p[:], us[:], vs[:], 1)
			}
			if int(p[0]) != sum || int(lo[0]) != l || int(hi[0]) != h {
				t.Fatal(n, repeat, s, sum, p, l, h, lo, hi)
			}
		}
	}
}

func TestShiftPlans(t *testing.T) {
	defer single.Start()()
	for _, c := range layoutCases {
		n := c.n
		a, b := c.inputs()
		plans := shiftPlans(a, b, n)
		counts := [3]int{}
		symmetric := map[int]int{}
		repairs, total := 0, 0
		tmp := make([]float32, n*n)
		lo, hi := make([]int32, n*n), make([]int32, n*n)
		for j, group := range pairPlans(a, b, n) {
			for h, old := range group {
				symmetric[old.d]++
				p := plans[j][h]
				counts[p.route]++
				if p.route == ordinary {
					t.Fatal("unexpected fallback", c)
				}
				if single.SGEMM == nil {
					continue
				}
				repairs += p.product(lo, hi, tmp, n)
				total += len(tmp)
				for i := range n {
					for col := range n {
						var sum int64
						for k := range n {
							sum += int64(p.left[i*n+k]) * int64(p.right[k*n+col])
						}
						if float64(tmp[i*n+col]) != float64(sum) {
							t.Fatal("raw shift", c, j, h, i, col)
						}
					}
				}
			}
		}
		t.Log(c.name, "old", symmetric, "fallback/direct/checked", counts, "repaired", repairs, "of", total)
		if single.SGEMM != nil {
			if c.seed == 0 && repairs != total {
				t.Fatal("adverse case", c, repairs, total)
			}
			for _, m := range preparedMethods(a, b, n, true, true) {
				if v := testing.AllocsPerRun(1, m.Run); v != 0 {
					t.Fatal("allocations", c, m.Name, v)
				}
			}
		}
	}
	if single.SGEMM != nil {
		// Force every pair to take the ordinary route and validate both outputs.
		a, b := inputs(128, 128)
		preparedMethods(a, b, 128, true, true)
	}
}
