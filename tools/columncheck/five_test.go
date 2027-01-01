package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func checkFive(t *testing.T, c fiveMap, x fiveTuple) {
	z, s := c.encode(x)
	if y := c.decode(z, s); y != x {
		t.Fatalf("rows %v got %v for %v via %d,%d", c.rows, y, x, z, s)
	}
}

func TestFivePlan(t *testing.T) {
	for k := 1; k <= 5; k++ {
		q := int64(2*k + 1)
		for _, c := range []fiveMap{cross5(q), shear5(q), uniform5(q).layout(q), search5(q).layout(q)} {
			// Enumerate every independent answer in the five-column box.
			for i := int64(0); i < q*q*q*q*q; i++ {
				var x fiveTuple
				f := i
				for j := range x {
					x[j] = f%q - q/2
					f /= q
				}
				checkFive(t, c, x)
			}
		}
	}
}

func TestFiveWide(t *testing.T) {
	rng := rand.New(rand.NewPCG(71239, 30944))
	for k := 1; k <= 4096; k++ {
		q := int64(2*k + 1)
		v := uniform5(q)
		if math.Abs(float64(v.b)-float64(v.p)*math.Sqrt(float64(q))) > 1.000001 {
			t.Fatal(k, v)
		}
		limit := design(k, 5, 2).lower().Int64()
		for _, c := range []fiveMap{cross5(q), shear5(q), v.layout(q)} {
			if c.cost() < limit {
				t.Fatal(k, c.rows, c.cost(), limit)
			}
			for i := range 12 {
				var x fiveTuple
				for j := range x {
					x[j] = int64(rng.IntN(2*k+1) - k)
					if i < 2 {
						x[j] = int64(k)
						if c.rows[i][j] < 0 {
							x[j] = -x[j]
						}
					}
				}
				checkFive(t, c, x)
			}
		}
	}
	ks := append([]int{511}, lengths...)
	want := []int64{32770, 32867, 60489, 93049, 110739, 170796, 262339, 742328}
	for pos, k := range ks {
		q := int64(2*k + 1)
		c := search5(q).layout(q)
		if got := min(c.cost(), cross5(q).cost(), shear5(q).cost()); got != want[pos] {
			t.Errorf("k=%d got %d want %d", k, got, want[pos])
		}
		for i := range 10000 {
			var x fiveTuple
			for j := range x {
				x[j] = int64(rng.IntN(2*k+1) - k)
				if i < 32 {
					x[j] = int64(k * (1 - 2*((i>>j)&1)))
				}
			}
			checkFive(t, c, x)
		}
	}
}

// Necessary and sufficient for all sums of K independent trit rows,
// after common powers of two have been removed. Test small virtual
// precisions by checking each reachable integer directly.
func exactRow(c fiveTuple, k, prec int64) bool {
	var p int64
	a := int64(math.MaxInt64)
	for _, v := range c {
		p += mag5(v)
		if v&1 != 0 {
			a = min(a, mag5(v))
		}
	}
	if a == math.MaxInt64 {
		panic("normalize first")
	}
	peak := k * p
	if peak%2 == 0 {
		peak -= a
	}
	return peak < int64(1)<<prec
}

func TestExactRow(t *testing.T) {
	for k := int64(1); k <= 4; k++ {
		for a := int64(1); a <= 11; a += 2 {
			for b := int64(0); b <= 11; b++ {
				for c := int64(0); c <= 11; c++ {
					maxOdd := int64(0)
					for x := -k; x <= k; x++ {
						for y := -k; y <= k; y++ {
							for z := -k; z <= k; z++ {
								v := mag5(x*a + y*b + z*c)
								for v != 0 && v%2 == 0 {
									v /= 2
								}
								maxOdd = max(maxOdd, v)
							}
						}
					}
					for p := int64(1); p <= 8; p++ {
						if exactRow(fiveTuple{a, b, c}, k, p) != (maxOdd < 1<<p) {
							t.Fatal(k, a, b, c, p, maxOdd)
						}
					}
				}
			}
		}
	}
}

func TestFiveLimit(t *testing.T) {
	c := cross5(1024)
	if c.cost() != 32801 || c.cost()*511 != 16761311 {
		t.Fatal(c.rows)
	}
	for _, row := range c.rows {
		if !exactRow(row, 511, 24) || exactRow(row, 512, 24) {
			t.Fatal(row)
		}
	}
	if !exactRow(fiveTuple{32257, 574}, 512, 24) {
		t.Fatal("row attaining 32831 should fit")
	}
	if !design(512, 5, 2).lower().IsInt64() || design(512, 5, 2).lower().Int64() != 32849 {
		t.Fatal("counting lower bound")
	}
	for p := int64(32832); p <= ((1<<24)-1)/511; p++ {
		a := p
		if p%2 == 0 {
			a = p / 2
		}
		if 512*p-a < 1<<24 {
			t.Fatal(p)
		}
	}
}
