package main

import (
	"math/rand/v2"
	"testing"
)

func TestStairsBound(t *testing.T) {
	// Check both linear identities and the tight envelope with integers.
	closer, above := 0, 0
	for q := int64(3); q <= stairLimit; q += 2 {
		p := stairConfig(q)
		d, j, h := p.d, p.j, p.h
		for i := range 3 {
			if d[i][0]+d[i][1]+d[i][2] != [3]int64{(j + 1) * (j + 1), j * (j + 1), j * j}[i] {
				t.Fatal("row sum", q, i)
			}
			for r := range 2 {
				if j*d[r][i]-(j+1)*d[r+1][i] != [3]int64{h[r][0], h[r][1] - h[r][0], -h[r][1]}[i] {
					t.Fatal("linked columns", q, i, r)
				}
			}
		}
		if 2*mag5(h[0][1]) > j || 2*mag5(h[1][0]) > j+1 {
			t.Fatal("off diagonal", q, h)
		}
		for i := range 2 {
			if (2*j+1+mag5(h[i][1-i]))*(q-1) >= 3*h[i][i] {
				t.Fatal("radius", q, i)
			}
		}
		c := p.layout().cost()
		u, v := 8*c-2, 8*q+25
		if u*u > q*v*v {
			t.Fatal("upper", q, c)
		}
		if 64*c*c > q*v*v {
			above++
		}
		if q <= 8193 && c < min(cross5(q).cost(), shear5(q).cost(), uniform5(q).layout(q).cost()) {
			closer++
		}
	}
	if closer == 0 || above == 0 {
		t.Fatal(closer, above)
	}
	t.Log("odd widths", (stairLimit-1)/2, "above envelope without constant", above, "below three direct controls through 8193", closer)
}

func TestStairsRoundTrip(t *testing.T) {
	var attempts [10]int
	run := func(p stairPlan, x fiveTuple) {
		c := p.layout()
		z, s := c.encode(x)
		got, n := p.recover(z, s)
		if got != x || c.decode(z, s) != x || n < 1 || n > 9 {
			t.Fatal(p.q, x, got, n)
		}
		attempts[n]++
	}
	for q := int64(3); q <= 9; q += 2 {
		p := stairConfig(q)
		for code := int64(0); code < q*q*q*q*q; code++ {
			var x fiveTuple
			v := code
			for i := range x {
				x[i] = v%q - q/2
				v /= q
			}
			run(p, x)
		}
	}
	rng := rand.New(rand.NewPCG(27, 5))
	for _, q := range []int64{11, 15, 17, 511, 651, 1023, 1025, 1537, 2049, 2305, 3073, 6007, 8193, 16385, 65535, 131071} {
		p := stairConfig(q)
		for code := range 243 {
			var x fiveTuple
			v := code
			for i := range x {
				x[i] = int64(v%3-1) * (q / 2)
				v /= 3
			}
			run(p, x)
		}
		for range 8192 {
			var x fiveTuple
			for i := range x {
				x[i] = rng.Int64N(q) - q/2
			}
			run(p, x)
		}
	}
	if attempts[1] == 0 || attempts[9] == 0 {
		t.Fatal(attempts)
	}
	t.Log("attempts", attempts[1:])
}

func TestStairsRightOperand(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 27))
	for _, q := range []int64{3, 7, 1023, 1025, 2049, 8193} {
		p := stairConfig(q)
		c := p.layout()
		for trial := range 32 {
			var want fiveTuple
			var z, s int64
			for range q / 2 {
				a := rng.Int64N(3) - 1
				var b fiveTuple
				for i := range b {
					b[i] = rng.Int64N(3) - 1
					if trial == 0 {
						a = 1
						b[i] = int64(2*(i%2) - 1)
					}
					want[i] += a * b[i]
				}
				u, v := c.encode(b)
				z += a * u
				s += a * v
			}
			if got := c.decode(z, s); got != want {
				t.Fatal(q, trial, got, want)
			}
		}
	}
}
