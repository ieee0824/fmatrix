package fmatrix

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestScaleBreakpointsExhaustive(t *testing.T) {
	// An independent enumeration of all 4-bit integer triples, with both
	// orientations if desired. Maximize (w.q)^2/(q.q), then check FP32 fit.
	for _, x := range [][]float32{{0, 0, 0}, {3, -7, 8}, {-8, 7, 7}, {1, -1, 0}, {3, 5, -7}, {.0345, -.6623, .112}, {1, 1, 1}, {-.0102, .0075, .0096}} {
		for _, both := range []bool{false, true} {
			fit := fitScales(x, 4, both, make([]scaleBreak, 0, 24))
			var errBest float64 = math.Inf(1)
			lo := -7
			if both {
				lo--
			}
			for i := lo; i <= 7; i++ {
				for j := lo; j <= 7; j++ {
					for h := lo; h <= 7; h++ {
						d := i*i + j*j + h*h
						if d == 0 {
							continue
						}
						s := (float64(x[0])*float64(i) + float64(x[1])*float64(j) + float64(x[2])*float64(h)) / float64(d)
						if !both && s < 0 {
							continue
						}
						var cost float64
						for z, q := range []int{i, j, h} {
							r := float64(x[z]) - s*float64(q)
							cost += r * r
						}
						errBest = min(errBest, cost)
					}
				}
			}
			var got float64 = math.Inf(1)
			for _, s := range fit {
				var c float64
				for _, v := range x {
					var q float64
					if s != 0 {
						q = min(7., max(float64(lo), math.RoundToEven(float64(v)/float64(s))))
					}
					r := float64(v) - float64(s)*q
					c += r * r
				}
				got = min(got, c)
			}
			if got > errBest+2e-12 {
				t.Fatal(x, both, fit, errBest, got)
			}
		}
	}
}
func TestFitLayoutsAndActivation16(t *testing.T) {
	rng := rand.New(rand.NewPCG(917, 33))
	for _, layout := range []ProjectionLayout{Q4Row, Q4Pair, Q4Pair32, Q8Row, Q8Pair, Q8Pair32} {
		for _, k := range []int{32, 96, 320, 512} {
			const m = 4
			w, x := make([]float32, m*k), make([]float32, k)
			for i := range w {
				w[i] = rng.Float32() - .4
			}
			for i := range x {
				x[i] = 2*rng.Float32() - 1
			}
			before, _ := PackProjection(w, m, k, layout)
			q := make([]int16, k)
			y := make([]float32, m)
			for _, both := range []bool{false, true} {
				p, ok := PackProjectionL2(w, m, k, layout, both)
				if !ok || p.Bytes() != before.Bytes() || !p.MulVec16(y, x, q) {
					t.Fatal(layout, k, both)
				}
				var peak float32
				for _, v := range x {
					peak = max(peak, v, -v)
				}
				for i := range m {
					var expected float32
					for off := 0; off < k; off += p.group {
						var old, new float64
						var dot int64
						for j := off; j < off+p.group; j++ {
							base := i*k + j
							v := w[base]
							a := float64(float32(before.q(i, j))*before.scale(base)) - float64(v)
							b := float64(float32(p.q(i, j))*p.scale(base)) - float64(v)
							old += a * a
							new += b * b
							dot += int64(p.q(i, j)) * int64(math.RoundToEven(float64(float32(x[j]*(32767/peak)))))
						}
						if new > old {
							t.Fatal("larger cost", layout, k, off, old, new)
						}
						expected += float32(float32(float32(dot)*(peak/32767)) * p.scale(i*k+off))
					}
					if y[i] != expected {
						t.Fatal("wrong value", i, y[i], expected)
					}
				}
				if testing.AllocsPerRun(5, func() { p.MulVec16(y, x, q) }) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}
func TestScaleSignAndLimits(t *testing.T) {
	w := make([]float32, 32)
	w[0], w[1], w[2] = 8, -7, 6
	w[16], w[17], w[18] = -8, 7, -6
	p, ok := PackProjectionL2(w, 2, 16, Q4Pair, true)
	if !ok || p.scale(0) != -1 || p.scale(16) != 1 || p.q(0, 0) != -8 || p.q(1, 0) != -8 {
		t.Fatal("orientation")
	}
	p, _ = PackProjection(make([]float32, 1024), 1, 1024, Q8Row)
	if p.MulVec16(make([]float32, 1), make([]float32, 1024), make([]int16, 1024)) {
		t.Fatal("depth limit")
	}
	if _, ok := PackProjectionL2(w, 2, 16, FP32x8, true); ok {
		t.Fatal("float fit")
	}
}
