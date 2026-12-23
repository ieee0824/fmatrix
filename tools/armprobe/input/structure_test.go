package main

import (
	"bytes"
	"testing"
)

func TestAlternationFormulas(t *testing.T) {
	for l := 1; l <= 4; l++ {
		d := 1 << l
		q := d * d
		for _, zip := range []bool{false, true} {
			p := encode(new(bytes.Buffer), waves(q, d, zip))
			u := 9*(q*q-q*d)/2 + (4*d+1)*q*d
			inside := q * d * (q + d - 2)
			if zip {
				u = (8*d+1)*(q*q-q*d)/2 + (4*d+1)*q*d
				inside = q * d * (2*q - q/d - 1)
			}
			if p.ZA != 2*q*d || p.ZB != p.ZA || p.S != uint64(2*q*q*d) || p.V != uint64(u-q*q) || p.R != uint64(inside) {
				t.Fatal("waves", l, zip, p, "expected visits", u-q*q)
			}
			p = encode(new(bytes.Buffer), changeTree(l, zip))
			u = 8*q*q - 2*q*q/d + q
			if zip {
				u = (6+2*l)*q*q + q
			}
			if p.ZA != q*(2*d+1) || p.ZB != p.ZA || p.K != 1+2*(4*q-1)/3+q || p.S != uint64(q*q*(2*d+1)) ||
				p.R != uint64(q*q*d+(q*q*(l+1)-q)/2) || p.V != uint64(u-q*q) {
				t.Fatal("tree", l, zip, p, "expected visits", u-q*q)
			}
		}
	}
}
