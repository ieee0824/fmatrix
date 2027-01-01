package main

import (
	"math/rand/v2"
	"testing"
)

func TestQuartetPrimary(t *testing.T) {
	rng := rand.New(rand.NewPCG(532188, 129))
	for _, b := range []int{quad25, quad32, quad129, quad145} {
		k := 1152
		if b == quad129 {
			k = 1024
		}
		base := b
		if b > 32 {
			base = 10
		}
		for iter := range 10000 {
			var d quadDigits
			for j := range d {
				d[j] = rng.IntN(2*k+1) - k
				if iter < 16 {
					d[j] = (2*((iter>>j)&1) - 1) * k
				}
			}
			z := d.primary(b)
			q := quadQuotients(b, z)
			for i, r := range []int{1, b, b * base, b * base * base} {
				if !(q[i]*r <= z && (q[i]+1)*r > z) {
					t.Fatalf("floor %d %d %d", z, r, q[i])
				}
			}
			if b > 32 {
				a, c, e := q[1]-d[1]-10*d[2]-100*d[3], q[2]-d[2]-10*d[3], q[3]-d[3]
				if a < -8 || a > 7 || c < -128 || c > 127 || e < -128 || e > 127 {
					t.Fatal(k, d, a, c, e)
				}
			}
		}
	}
}

func TestQuartetTable(t *testing.T) {
	rnd := rand.New(rand.NewPCG(8, 53213))
	for k := 1; k <= 14; k++ {
		for _, words := range []int{1, 3, 4, 5, 12} {
			const n = 253
			a := newQuadAux(k, n, words)
			for i := range a.input {
				for j := range a.input[i] {
					a.input[i][j] = rnd.Uint64()
				}
			}
			a.prepare()
			right := make([]int8, k*n)
			for i := range right {
				right[i] = int8(rnd.IntN(3)) - 1
				if i/n < 5 && i%n < 243 {
					u := i % n
					for range i / n {
						u /= 3
					}
					right[i] = int8(u%3) - 1
				}
			}
			code := quadCodes(right, k, n)
			for _, prep := range []bool{true, false, true} {
				a.mul(code, prep)
				for w := range words {
					for col := range n {
						var v uint64
						for l := range k {
							v += a.input[(w/4)*k+l][w%4] * uint64(right[l*n+col])
						}
						if v != a.get(w, col) {
							t.Fatal(k, w, col, v, a.get(w, col))
						}
					}
				}
			}
		}
	}
}

func quadReference(p *quartetPlan, r *rowData, j int) {
	for i := range p.h {
		for col := range r.n {
			var z float32
			for l := range r.k {
				z += p.left[i*r.k+l] * float32(r.b[j][l*r.n+col])
			}
			p.product[i*r.n+col] = z
		}
	}
}

func checkQuadCounts(t *testing.T, p *quartetPlan, s quartetStats) {
	t.Helper()
	cases := p.h * p.n / 4
	if p.b < 100 {
		if s.fast+s.inspected != cases || p.b == quad25 && s.fast > 0 || s.wide > 12*s.inspected || s.common > s.wide || s.dots > 4*s.rejects+s.common || s.changed > s.dots-4*s.rejects {
			t.Fatal(p.b, cases, s)
		}
	} else if s.fast+s.inspected+s.wide+s.common+s.changed != 0 || s.dots != 4*s.rejects {
		t.Fatal(p.b, s)
	}
}

func TestQuartetProduct(t *testing.T) {
	var fast, slow, changed, reject int
	for idx, k := range []int{1, 2, 5, 11, 383, 768, 1024, 1152} {
		r := drawRows(rectCase{"quads", 64 * (1 + idx%3), k, 9, uint64(42210 + idx)})
		for iter := range 2 {
			if iter == 1 {
				for i := range r.a {
					r.a[i] = 1 - 2*int8((i/k)%2)
				}
				for j, b := range r.b {
					for i := range b {
						b[i] = 1 - 2*int8((j+i%r.n)%2)
						if i/r.n >= (i%r.n)*k/8 {
							b[i] = 0
						}
					}
				}
				r.reference()
			}
			masks := r.supports()
			for _, b := range []int{quad32, quad25, quad129, quad145} {
				if k > 1024 && b == quad129 {
					continue
				}
				p := r.quartets(b, masks)
				p.table.prepare()
				dst := make([]float32, r.m*r.n)
				for j := range r.b {
					code := quadCodes(r.b[j], r.k, r.n)
					quadReference(p, r, j)
					var prev quartetStats
					for i, hold := range []bool{false, true} {
						p.table.mul(code, hold)
						for i := range dst {
							dst[i] = 9999
						}
						var st quartetStats
						p.decode(j, dst, &st)
						checkQuadCounts(t, p, st)
						if i == 1 && prev != st {
							t.Fatal("different work", prev, st)
						}
						prev = st
						fast += st.fast
						slow += st.inspected
						changed += st.changed
						reject += st.rejects
						for a, x := range r.want[j] {
							if dst[a] != float32(x) {
								t.Fatal("quartet", r.m, k, j, b, a, x, dst[a], st)
							}
						}
					}
				}
			}
		}
	}
	if min(fast, slow, changed, reject) == 0 {
		t.Fatal(fast, slow, changed, reject)
	}
}

// The sharp cutoff on a read of all twelve fields is independent of
// the earlier floating-point precision test.
func TestQuartetCutoff(t *testing.T) {
	for _, x := range []quadDigits{{-128, -893, 0, 0}, {127, 893, 0, 0}} {
		var q [4]quadDigits
		q[0] = quadQuotients(32, x.primary(32))
		d := quadDifference(&q, x.narrow(32))
		if quadSmall32(d, 893) || !quadSmall32(d, 892) || quadRead32(q[0], d+4*quadUnit) == x {
			t.Fatal(x, q, d)
		}
	}
}
