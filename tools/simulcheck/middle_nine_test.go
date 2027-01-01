package main

import "testing"

func TestMiddleNine(t *testing.T) {
	v := middleNine()
	const s = 380
	n, span, cost, peak, recheck := 1, 1, 0, 0, 0
	for i, d := range v {
		r, y := d.bounds()
		if d.p != 1+(s+r)/d.b || d.q != 1+(s+y+d.p-1)/d.c {
			t.Fatal(i, d)
		}
		n *= d.p * d.q
		span += (d.p - 1 + d.c*(d.q-1)) * d.beta
		cost += d.beta
		peak = max(peak, s*(1+d.b+d.b*d.c))
		recheck += y * d.beta
	}
	if n != 10077696 || span != 13106128 || cost != 43027 || peak != 16667180 || recheck != 4702391 ||
		cost*s > 1<<24 || peak > (1<<24)-512 || recheck > 1<<24 {
		t.Fatal(n, span, cost, peak, recheck)
	}
	seen := make([]uint64, (span+63)/64)
	count := 0
	var visit func(int, int)
	visit = func(i, x int) {
		if i == len(v) {
			mask := uint64(1) << (x % 64)
			if seen[x/64]&mask != 0 {
				t.Fatal("collision", x)
			}
			seen[x/64] |= mask
			count++
			return
		}
		d := v[i]
		for u := range d.p {
			for a := range d.q {
				visit(i+1, x+d.beta*(u+d.c*a))
			}
		}
	}
	visit(0, 0)
	if n != count {
		t.Fatal(count, n)
	}
	t.Log("nine pairs, distinct values", count, "span", span, "coefficient sum", cost)
}

func TestMiddleNineGaps(t *testing.T) {
	low := [50]bool{}
	for u := range 3 {
		for mask := range 16 {
			x := 16*u + 2*(mask&1) + 3*(mask>>1&1) + (mask & 12)
			if low[x] {
				t.Fatal("low", x)
			}
			low[x] = true
		}
	}
	for x, ok := range low {
		if ok == (x == 1 || x == 48) {
			t.Fatal(x)
		}
	}
	allowed := map[int]bool{16: true, 120: true, 220: true, 236: true, 340: true, 440: true, 456: true, 472: true}
	for a := -2; a <= 2; a++ {
		for b := -2; b <= 2; b++ {
			for d := -1; d <= 1; d++ {
				if a == 0 && b == 0 && d == 0 {
					continue
				}
				delta := oddAbs(220*a + 456*b + 1472*d)
				if delta >= 526 {
					continue
				}
				if _, ok := allowed[delta]; !ok {
					t.Fatal(a, b, d, delta)
				}
				allowed[delta] = false
				for i := -2; i <= 2; i++ {
					for j := -2; j <= 2; j++ {
						if oddAbs(delta-51*(2*i+3*j)) < 16 {
							t.Fatal(delta, i, j)
						}
					}
				}
			}
		}
	}
	for d, missing := range allowed {
		if missing {
			t.Fatal(d)
		}
	}
}
