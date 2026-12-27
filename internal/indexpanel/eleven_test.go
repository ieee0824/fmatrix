//go:build !armprobe || elevenprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestElevenSingles(t *testing.T) {
	var p Eleven
	p.dictionary()
	count := 0
	var seen [330]bool
	for d := uint32(3); d < 128; d++ {
		for c := uint32(2); c < d; c++ {
			for b := uint32(1); b < c; b++ {
				for a := uint32(0); a < b; a++ {
					s := a | b<<8 | c<<16 | d<<24
					r := highRank(s)
					if r >= 330 || p.singles(r, lowDigits(s)) != s {
						t.Fatal(s, r)
					}
					seen[r] = true
					count++
				}
			}
		}
	}
	if count != 10668000 || slices.Contains(seen[:], false) {
		t.Fatal("missing tuple", count)
	}
}

func TestElevenProduct(t *testing.T) {
	for _, m := range []int{1, 2, 17, 63, 64, 65, 129, 513, 4096} {
		c := quotaColumns(m)
		local, err := PackQuotaLocal(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		p, err := PackEleven(slices.Clone(c), m, 128, 16)
		if err != nil || p.Bytes() != 11*m+1320 || p.WorkLen4() != 3150 {
			t.Fatal(err)
		}
		for i := range m {
			if p.row(i) != [3]uint32(local.words[3*i:3*i+3]) {
				t.Fatal("different choice", m, i)
			}
		}
		checkNarrowProduct(t, m, c, p)
		c[len(c)-1] = c[len(c)-2]
		if _, err := PackEleven(c, m, 128, 16); err != ErrShape {
			t.Fatal("accepted duplicate")
		}
	}
}

func checkNarrowProduct(t *testing.T, m int, c []byte, p Product) {
	t.Helper()
	w, b := make([]uint32, p.WorkLen4()+1), make([]int8, 512)
	dst, want := make([]int32, 4*m+1), make([]int32, 4*m)
	for pass := range 35 {
		for j := range b {
			switch pass {
			case 0:
				b[j] = -128
			case 1:
				b[j] = 127
			case 2:
				b[j] = int8(23*j + j/7)
			default:
				b[j] = 0
			}
		}
		if pass >= 3 {
			for j := range 4 {
				b[16*(pass-3)+5*j] = 1
			}
		}
		clear(want)
		for i, x := range c {
			for j := range 4 {
				want[4*(i/16)+j] += int32(b[4*int(x)+j])
			}
		}
		for i := range dst {
			dst[i] = 0x213633
		}
		for i := range w {
			w[i] = 0xccedf122
		}
		err := p.Mul4(dst[:4*m], b, w[:len(w)-1])
		if err != nil || !slices.Equal(dst[:4*m], want) || w[len(w)-1] != 0xccedf122 || dst[4*m] != 0x213633 {
			t.Fatal(err, m, pass)
		}
	}
	if a := testing.AllocsPerRun(10, func() { _ = p.Mul4(dst[:4*m], b, w) }); a != 0 {
		t.Fatal(a)
	}
	if p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[:4*m], b[:511], w) != ErrShape || p.Mul4(dst[:4*m], b, w[2:]) != ErrShape {
		t.Fatal("accepted short buffers")
	}
}
