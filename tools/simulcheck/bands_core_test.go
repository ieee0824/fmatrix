package main

import "testing"

func bandPow(n, k int) int {
	v := 1
	for range k {
		v *= n
	}
	return v
}

// For a signed base p digit in [1-p,p-1], the weighted sum is zero
// only when every digit is zero. These two sums separate the low
// prefix, the remaining low carries, and all middle carries.
func TestBandSuffix(t *testing.T) {
	for _, k := range []int{1024, 1152} {
		v := bandChoice(k)
		d, u := v.mid[v.skip], -v.low[v.skip]
		prefix := bandPow(v.p, v.skip) - 1
		suffix := bandPow(v.p, v.g-v.skip) - 1
		if d <= prefix || v.c%d != 0 || (v.b*u)%d != 0 {
			t.Fatal(v)
		}
		p, h := 1+v.b*u/d, v.c/d
		gcd := func(a, b int) int {
			for b != 0 {
				a, b = b, a%b
			}
			return a
		}
		if gcd(p, h) != 1 || p <= prefix+d*suffix {
			t.Fatal(v, p, h)
		}
		for i := range v.g {
			if i < v.skip {
				if v.low[i] != 0 || v.mid[i] != bandPow(v.p, i) {
					t.Fatal(v)
				}
			} else {
				power := bandPow(v.p, i-v.skip)
				if v.low[i] != -power*u || v.mid[i] != d*power {
					t.Fatal(v)
				}
			}
		}
		for a := -suffix; a <= suffix; a++ {
			for c := -prefix - d*suffix; c <= prefix+d*suffix; c++ {
				if h*c == p*a && (a != 0 || c != 0) {
					t.Fatal(v, p, h, a, c)
				}
			}
		}
	}
}

// Independent enumeration for the potentially nonzero low carries.
// Once the low ones vanish, a superincreasing test certifies the mid ones.
func TestBandShort(t *testing.T) {
	for _, k := range []int{512, 768} {
		v := bandChoice(k)
		radius := 0
		for i := range v.g {
			if v.mid[i] <= radius {
				t.Fatal(v, i, radius)
			}
			radius += (v.q - 1) * v.mid[i]
		}
		total := bandPow(2*v.p-1, v.g)
		for code := range total {
			d, n := 0, code
			any := false
			for i := range v.g {
				a := n%(2*v.p-1) - (v.p - 1)
				n /= 2*v.p - 1
				d += a * (v.b*v.low[i] - v.mid[i])
				any = any || a != 0
			}
			if any && d%v.c == 0 && oddAbs(d/v.c) <= radius {
				t.Fatal(v, code, d)
			}
		}
	}
}

// A weak inequality in the lower bound admits a false zero even when
// both packed observations agree. The first two x terms are omitted.
func TestBandStrictBoundary(t *testing.T) {
	v := bandChoice(1024)
	sum := 0
	for i, d := range [][2]int{{804, -4}, {-201, 1}} {
		if d[0]+v.b*d[1] != 0 {
			t.Fatal("primary")
		}
		sum += v.low[i]*d[0] + v.mid[i]*d[1]
		limit := v.limits(0, oddAbs(d[0]), oddAbs(d[1]))
		if (limit.low < 0) != (i == 0) {
			t.Fatal(limit)
		}
	}
	if sum != 0 {
		t.Fatal(sum)
	}
}

func TestBandPredicted(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		v := bandChoice(k)
		if v.checkBound() >= 1<<24 {
			t.Fatal(k, v)
		}
		if v.p*v.b > 2048 || v.q*v.c > 2048 {
			t.Fatal(v)
		}
		t.Log(k, v.checkBound())
	}
}
