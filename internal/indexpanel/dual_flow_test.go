//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

// Enumerate all vectors on the shorter axis, then minimize the other
// coordinates independently. This reference uses neither thresholds
// nor the structural sign and error bounds used by the fast search.
func literalDual(x []int8, m, k, j, q, c int) (radixBill, int8) {
	a := (m + q - 1) / q
	r, s := min(a, q), max(a, q)
	n := 1
	for range r {
		n *= 3
	}
	best, base := radixInfinity, int8(-1)
	signs := make([]int, r)
	for p := range 2 {
		for v := range n {
			z := radixBill{units: p}
			tmp := v
			for i := range signs {
				h := tmp%3 - 1
				tmp /= 3
				signs[i] = h
				z.units += max(h, -h)
			}
			for l := range s {
				col := radixInfinity
				for w := -1; w <= 1; w++ {
					e := 0
					for i, h := range signs {
						t := i*q + l
						if a > q {
							t = l*q + i
						}
						if t >= m {
							continue
						}
						d := int(x[t*k+j]) - p - h - w
						e += max(d, -d)
					}
					col = cheaperBill(col, radixBill{max(w, -w) + c*e, e})
				}
				z = z.add(col)
			}
			if z.less(best) {
				best, base = z, int8(p)
			}
		}
	}
	return best, base
}

func checkDualCut(t *testing.T, g *dualFlow, x []int8, m, k, j, q, c int, strict bool) radixBill {
	t.Helper()
	a := (m + q - 1) / q
	hi, lo := make([]int8, a), make([]int8, q)
	want, p := literalDual(x, m, k, j, q, c)
	got, base, ok := g.column(x, m, k, j, q, c, want, hi, lo)
	if !ok || want != got || p != base {
		t.Fatalf("dual %v m%d k%d j%d q%d c%d literal %v/%d cut %v/%d %v", x, m, k, j, q, c, want, p, got, base, ok)
	}
	z := radixBill{units: int(base)}
	for _, arr := range [][]int8{hi, lo} {
		for _, y := range arr {
			if y < -1 || y > 1 {
				t.Fatal("sign", y)
			}
			z.units += int(max(y, -y))
		}
	}
	var pos, neg bool
	for _, y := range lo {
		pos = pos || y > 0
		neg = neg || y < 0
	}
	if pos && neg {
		t.Fatal("two low signs", m, q, base, hi, lo)
	}
	for i := range m {
		y := base + hi[i/q] + lo[i%q]
		if y < -1 || y > 2 {
			t.Fatal("prediction", m, q, base, hi, lo)
		}
		d := int(x[i*k+j] - y)
		z.errors += max(d, -d)
	}
	z.units += z.errors * c
	if z != want {
		t.Fatal("decoded", m, q, base, hi, lo, z, want)
	}
	if strict {
		room := want
		room.errors--
		if _, _, ok := g.column(x, m, k, j, q, c, room, nil, nil); ok {
			t.Fatal("strict budget", room, want)
		}
	}
	return got
}

func TestDualCut(t *testing.T) {
	var g dualFlow
	total := 0
	for m := 3; m <= 10; m++ {
		x := make([]int8, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range x {
				x[i] = int8(mask >> i & 1)
			}
			for q := 2; q < m; q++ {
				for _, c := range []int{3, 11} {
					checkDualCut(t, &g, x, m, 1, 0, q, c, true)
					total++
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(20261227, 1227))
	for i := range 160 {
		m, k := 11+rng.IntN(37), 1+rng.IntN(128)
		x := make([]int8, m*k)
		for j := range x {
			x[j] = int8(rng.IntN(2))
		}
		q, j := 2+rng.IntN(m-2), rng.IntN(k)
		checkDualCut(t, &g, x, m, k, j, q, 3+(i%2)*8, true)
	}
	t.Log(total, "binary split and price combinations, 160 panels with stride")
}

func TestDualSignWitness(t *testing.T) {
	var g dualFlow
	for _, x := range []string{"1111001000", "011100100", "100011011"} {
		b := make([]int8, len(x))
		for i := range b {
			b[i] = int8(x[i] - '0')
		}
		for _, c := range []int{3, 11} {
			z := checkDualCut(t, &g, b, len(b), 1, 0, 3, c, true)
			hi, lo := make([]int8, (len(b)+2)/3), make([]int8, 3)
			_, p, _ := g.column(b, len(b), 1, 0, 3, c, radixInfinity, hi, lo)
			if len(b) == 10 {
				if z != (radixBill{3 + c, 1}) || hi[0] != 1 || hi[3] != -1 || p != 0 {
					t.Fatal("three signs", z, p, hi, lo)
				}
			} else {
				d := b[0] - p - hi[0] - lo[0]
				if max(d, -d) != 2 || z.errors != 2 {
					t.Fatal("double correction", z, p, hi, lo)
				}
			}
		}
	}
}

func TestDualCutLargeBill(t *testing.T) {
	const m = 65535
	x := make([]int8, m)
	for i := range x {
		x[i] = int8(i/256+i%256) & 1
	}
	var g dualFlow
	z, _, ok := g.column(x, m, 1, 0, 256, 11, radixInfinity, nil, nil)
	// Each of 16383 disjoint complete 2-by-2 checkerboards forces
	// two repairs. The missing corner leaves just three cells in the
	// final tile, all matched by +1 on the last row and column.
	// One reference can improve constant zero by at most one repair.
	if !ok || z != (radixBill{11*32766 + 2, 32766}) || int64(z.units)*int64(3*m+1) < 1<<32 {
		t.Fatal("64-bit capacity", ok, z)
	}
}
