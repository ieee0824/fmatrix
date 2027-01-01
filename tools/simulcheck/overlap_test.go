//go:build goexperiment.simd

package main

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestMaskCertificate(t *testing.T) {
	all := ^uint64(0)
	a := []positions{{all, all, 0}}
	b := []positions{{all, all >> 1, all}}
	if !certify(a, b, 1) || certify(a, b, 0) || certify(a, a, 1) {
		t.Fatal("127 vs 128")
	}
	if !certify(make([]positions, 16), make([]positions, 32), 512) ||
		certify(make([]positions, 16), make([]positions, 33), 512) {
		t.Fatal("limit")
	}
	// Compare against a direct all-lines check on random rectangles.
	g := rand.New(rand.NewPCG(559, 1))
	for k := 127; k <= 192; k++ {
		const m, n = 13, 7
		for trial := range 5 {
			draw := func(l int) []int8 {
				z := make([]int8, l*k)
				for i := range z {
					if g.IntN(100) < 60+trial*10 {
						z[i] = int8(2*g.IntN(2) - 1)
					}
				}
				return z
			}
			x, u, y, v := draw(m), draw(m), draw(n), draw(n)
			left, right := exceptional(x, u, m, k, false), exceptional(y, v, n, k, true)
			want := true
			for _, s := range [][]int8{x, u} {
				for _, p := range [][]int8{y, v} {
					for i := range m {
						for col := range n {
							num := 0
							for j := range k {
								if s[i*k+j] != 0 && p[j*n+col] != 0 {
									num++
								}
							}
							if num >= 128 {
								want = false
							}
						}
					}
				}
			}
			if certify(left, right, -1) != want {
				t.Fatal(m, n, k, trial)
			}
		}
	}
}

func TestOverlapCases(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range overlapCases {
		a, b := c.inputs()
		r := prepareRect(a, b, c.m, c.k, c.n)
		e := extend(r)
		for _, m := range r.methods(true) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
		var out [count][]float32
		for i := range out {
			out[i] = make([]float32, c.m*c.n)
		}
		total, base, extra, limited, repairs, peak := 0, 0, 0, 0, 0, 0
		for j := range b {
			p, q := e.run(r, j, &out, -1)
			extra += p
			repairs += q
			p, _ = e.run(r, j, &out, comparisonLimit)
			limited += p
			for h, pair := range r.pairs[j] {
				if pair.route != ordinary {
					base++
					continue
				}
				n := len(e.a[h]) * len(e.b[j][h])
				total += n
				peak = max(peak, n)
				if !certify(e.a[h], e.b[j][h], -1) {
					continue
				}
				// Check raw packed sums of the newly accepted pairs too.
				x := e.pairs[j][h]
				y := out[0]
				single.SGEMM(y, x.left, x.right, c.m, c.k, c.n, c.k)
				for row := range c.m {
					for col := range c.n {
						var sum int64
						for k := range c.k {
							sum += int64(x.left[row*c.k+k]) * int64(x.right[k*c.n+col])
						}
						if float64(sum) != float64(y[row*c.n+col]) {
							t.Fatal(c, j, h, row, col)
						}
					}
				}
			}
		}
		t.Log(c.name, "packed initial/full/limited", base, extra, limited, "checks total/max", total, peak, "repairs", repairs)
	}
}

// One row and one column overlap in exactly 127 positions, even though
// individually both have 128. Their aligned signs force a repair.
// Changing just one coordinate creates a genuinely unsafe low digit.
func TestOverlapCarry(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	c := rectCase{"counterexample", 17, 129, 9, 559}
	a, b := c.inputs()
	for h := range a {
		for i := range a[h] {
			a[h][i] = 1
			if i%c.k == 128 {
				a[h][i] = 0
			}
		}
		for j := range b {
			for i := range b[j][h] {
				b[j][h][i] = 1
				if i/c.n == 127 {
					b[j][h][i] = 0
				}
			}
		}
	}
	var y [count][]float32
	for i := range y {
		y[i] = make([]float32, c.m*c.n)
	}
	for _, accept := range []bool{true, false} {
		r := prepareRect(a, b, c.m, c.k, c.n)
		r.methods(true)
		e := extend(r)
		// Both operands have two full sets of long lines. At 612
		// comparisons the capped version falls back even when safe.
		for _, limit := range []int{comparisonLimit, 4 * c.m * c.n, -1} {
			p, q := e.run(r, 0, &y, limit)
			want := 0
			if accept && limit != comparisonLimit {
				want = count / 2
			}
			if p != want || q != want {
				t.Fatal(accept, limit, p, q, want)
			}
		}
		for h := range b[0] {
			b[0][h][127*c.n] = 1
		}
	}
}
