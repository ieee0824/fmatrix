package main

import "testing"

// Checking all nonnegative carry tuples also detects every accidental
// zero in the symmetric signed box: each signed tuple is the difference
// of its positive and negative parts. At most 2.1 MiB for one bitmap.
func TestMiddleWitnesses(t *testing.T) {
	for _, tc := range []struct{ k, g, size, span, bound int }{
		{512, 8, 16777216, 16777216, 2796160},
		{768, 6, 12960000, 12962400, 1855928},
		{768, 5, 1048576, 2857312, 473528},
		{1024, 4, 1679616, 6764976, 671832},
		{1152, 4, 5764801, 17063809, 1421984},
	} {
		v := middleChoice(tc.k, tc.g)
		count, span, bound := 1, 1, 0
		for i, d := range v[:tc.g] {
			_, s := d.bounds()
			bound += d.beta * s
			count *= d.p * d.q
			span += d.beta * (d.p - 1 + d.c*(d.q-1))
			prefix := middleChoice(tc.k, i+1)
			if tc.k != 768 || tc.g != 6 || i == 5 || i < 2 {
				if prefix[i] != d {
					t.Fatal(tc, i)
				}
			}
			if d.beta*max(1, d.c) >= 1<<24 {
				t.Fatal("single carry not exact", d)
			}
		}
		if v[0].beta != 1 || count != tc.size || span != tc.span || bound != tc.bound || bound >= 1<<24 {
			t.Fatal(tc, count, span, bound)
		}
		seen := make([]uint64, (span+63)/64)
		total := 0
		var visit func(int, int)
		visit = func(i, x int) {
			if i >= tc.g {
				mask := uint64(1) << (x % 64)
				if seen[x/64]&mask != 0 {
					t.Fatal("ambiguous", tc, x)
				}
				seen[x/64] |= mask
				total++
				return
			}
			d := v[i]
			for a := 0; a < d.p; a++ {
				for b := 0; b < d.q; b++ {
					visit(i+1, x+d.beta*(a+d.c*b))
				}
			}
		}
		visit(0, 0)
		if total != count {
			t.Fatal(tc, total, count)
		}
		t.Log(tc.k, tc.g, count, span, span-count)
	}
}

// Relaxing the first bound by one produces identical check, primary,
// and observed digits. Both the strict and the precomputed test must
// distinguish this case.
func TestMiddleStrict(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		v := middleChoice(k, middleLength(k))
		a0, a1 := v[0].p, -1
		if v[0].beta*a0+v[1].beta*a1 != 0 {
			t.Fatal(k)
		}
		r, _ := v[0].bounds()
		x, _ := v[0].limits()
		if x+1+r != a0*v[0].b {
			t.Fatal(v)
		}
	}
}
