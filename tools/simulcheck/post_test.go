//go:build goexperiment.simd

package main

import (
	"math/rand/v2"
	"simd"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func TestPostFallback(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const m, k, n = 13, 192, 17
	var a six
	var b [benchpair.Changes]six
	for i := range a {
		a[i] = make([]int8, m*k)
		for j := range b {
			b[j][i] = make([]int8, k*n)
		}
	}
	for h := range k {
		row := []int8{0, 0, 0, 0, 0, 0}
		col := []int8{0, 0, 0, 0, 0, 0}
		// Pair 0 cannot represent its true odd packed answer 2^24+1.
		if h < 128 {
			row[1], col[1] = 1, 1
		}
		if h == 128 {
			row[0], col[0] = 1, 1
		}
		// Pair 1 would wrap the low byte. Pair 2 would carry to high.
		if h < 159 {
			row[2], col[2] = 1, 1
		}
		if h < 140 {
			row[4], col[5] = 1, 1
		}
		for i := range a {
			for y := range m {
				a[i][y*k+h] = row[i] * (1 - 2*int8(y%2))
			}
			for j := range b {
				for x := range n {
					b[j][i][h*n+x] = col[i] * (1 - 2*int8((j+x)%2))
				}
			}
		}
	}
	r := prepareRect(a, b, m, k, n)
	r.postStudy()
	p := postPrepare(r)
	var dst [count][]float32
	for i := range dst {
		dst[i] = make([]float32, m*n)
	}
	for j := range b {
		if packed, replaced := p.run(r, j, &dst); packed != 3 || replaced != 3 {
			t.Fatal(j, packed, replaced)
		}
	}
}

func TestPostCases(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range postCases {
		a, b := c.inputs()
		r := prepareRect(a, b, c.m, c.k, c.n)
		for _, m := range r.postStudy() {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
		p := postPrepare(r)
		var dst [count][]float32
		for i := range dst {
			dst[i] = make([]float32, c.m*c.n)
		}
		total, replaced, checks, peak := 0, 0, 0, 0
		for j := range b {
			n, re := p.run(r, j, &dst)
			total += n
			replaced += re
			for h, pair := range p.pairs[j] {
				cost := len(p.left[h]) * len(p.right[j][h])
				peak = max(peak, cost)
				if pair.route == ordinary || !mixCheck(p.left[h], p.right[j][h], comparisonLimit) {
					continue
				}
				checks += cost
				z := dst[0]
				single.SGEMM(z, pair.left, pair.right, c.m, c.k, c.n, c.k)
				for row := range c.m {
					for col := range c.n {
						var sum int64
						for q := range c.k {
							sum += int64(pair.left[row*c.k+q]) * int64(pair.right[q*c.n+col])
						}
						if float64(z[row*c.n+col]) != float64(sum) {
							t.Fatal("raw packed sum", c, j, h, row, col)
						}
					}
				}
			}
		}
		t.Log(c.name, "packed/replaced/comparisons/max candidates", total, replaced, checks, peak)
	}
}

func TestPostProof(t *testing.T) {
	const w = postLow + 256*postMiddle + (1<<17)*postHigh
	// At most 255 inexact additions, at most one unit each.
	if w+255 >= 1<<25 || w+255+postBias2 > 1<<25 || (1<<24)-postBias1 > postBias2 {
		t.Fatal("partial sums not covered")
	}
	// Exact accepted triples comprise the Cartesian product of three
	// signed intervals, even when l or t could have wrapped.
	for h := -postHigh; h <= postHigh; h++ {
		for mid := -postMiddle; mid <= postMiddle; mid++ {
			for l := -postLow; l <= postLow; l++ {
				z := (h << 17) + (mid << 8) + l
				accept := ((z+postBias1)|(z+postBias2))&postMask == 0
				want := l >= -64 && l < 64 && mid >= -postWidth && mid < postWidth && h >= -64 && h < 64
				if accept != want {
					t.Fatal(l, mid, h, z, accept)
				}
			}
		}
	}
}

func TestPostReader(t *testing.T) {
	n := 16*simd.Int32s{}.Len() + 7
	x, y := make([]float32, n), make([]float32, n)
	for j := range n {
		for _, z := range []int32{0, -64, 63, 64, -65, 191, -191, -104 << 8, 103 << 8, -105 << 8, 104 << 8, 407 << 8, -407 << 8, -64 << 17, 63 << 17, -65 << 17, 64 << 17, 190 << 17, -190 << 17, 25000000, -25000000} {
			clear(x)
			x[j] = float32(z)
			got := postRead(y, x, x)
			if got != (((z+postBias1)|(z+postBias2))&postMask != 0) {
				t.Fatal(j, z, got)
			}
			if !got && (y[j] != float32(int8(z)) || x[j] != float32((z+65536)>>17)) {
				t.Fatal(j, z, x[j], y[j])
			}
		}
	}
}

func TestMixCheck(t *testing.T) {
	g := rand.New(rand.NewPCG(560, 2))
	const m, n = 7, 11
	for _, k := range []int{135, 136, 161, 184, 192, 193, 224, 256} {
		for trial := range 121 {
			draw := func(size int) []int8 {
				x := make([]int8, size)
				for j := range x {
					if g.IntN(100) < 60+trial%41 {
						x[j] = 1 - 2*int8(g.IntN(2))
					}
				}
				return x
			}
			a, u, b, v := draw(m*k), draw(m*k), draw(k*n), draw(k*n)
			p, q := weighted(a, u, m, k, false), weighted(v, b, n, k, true)
			want := true
			for i := range m {
				for j := range n {
					num := 0
					for h := range k {
						if a[i*k+h]*v[h*n+j] != 0 {
							num += 2
						}
						if u[i*k+h]*b[h*n+j] != 0 {
							num++
						}
					}
					want = want && num <= postMiddle
				}
			}
			if mixCheck(p, q, -1) != want || mixCheck(p, q, 13) != (want && len(p)*len(q) <= 13) {
				t.Fatal(k, trial, len(p), len(q), want)
			}
		}
	}
}
