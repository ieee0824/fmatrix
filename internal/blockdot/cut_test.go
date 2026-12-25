//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func cutCases(f func(a, b []int8, m, k, limit int, opt bool)) {
	rng := rand.New(rand.NewPCG(3181, 71011))
	for _, k := range []int{1, 3, 4, 7, 8, 11, 31, 63, 64, 65, 127, 128, 255, 256, 257, 259, 531, 1029} {
		m := 13
		a := make([]int8, m*k)
		b := make([]int8, 4*k)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		for j := range k {
			a[k+j] = -128
			a[2*k+j] = 127
			a[3*k+j] = int8(rng.Uint32())
			if j%3 == 0 {
				a[4*k+j] = -91
				a[5*k+j] = 127
			}
			if j%5 == 0 {
				a[6*k+j] = -45
			}
			if j%5 == 1 {
				a[6*k+j] = 14
			}
			a[7*k+j] = int8(j)
			for i := 8; i < m-1; i++ {
				if rng.IntN(6) == 0 {
					a[i*k+j] = int8(rng.IntN(5) - 2)
				}
			}
		}
		for _, lim := range []int{1, 4, 17, 256} {
			f(a, b, m, k, lim, false)
			f(a, b, m, k, lim, true)
		}
	}
	f(make([]int8, 4*19), make([]int8, 4*19), 4, 19, 8, true)
	k := 65536
	a, b := make([]int8, 2*k), make([]int8, 4*k)
	for j := range k {
		a[j] = -128
		a[k+j] = 127
		for d, v := range []int8{-128, 127, -1, 1} {
			b[4*j+d] = v
		}
	}
	f(a, b, 2, k, 1, false)
	f(a, b, 2, k, 256, false)
}

func TestCutProducts(t *testing.T) {
	cutCases(func(a, b []int8, m, k, limit int, opt bool) {
		p := TryCut4(a, m, k, limit, opt)
		if p == nil {
			t.Fatal("packing", m, k, limit, opt)
		}
		cutUnpack(t, p, a, limit)
		want := jointReference(a, b, m, k)
		dst := make([]int32, 4*m+1)
		w := make([]uint32, p.WorkLen4()+1)
		for j := range want {
			dst[j] = ^want[j]
		}
		dst[len(want)] = -971
		for j := range w {
			w[j] = 12345167
		}
		if p.MulGo4(dst[:4*m], b, w[:len(w)-1]) != nil || !slices.Equal(dst[:4*m], want) ||
			dst[len(want)] != -971 || w[len(w)-1] != 12345167 {
			t.Fatal("product", k, limit, opt)
		}
		if p.MulGo4(dst, b, w) != ErrShape || p.MulGo4(dst[:4*m], b[:len(b)-1], w) != ErrShape ||
			(len(w) > 1 && p.MulGo4(dst[:4*m], b, w[:len(w)-2]) != ErrShape) {
			t.Fatal("shape")
		}
		if testing.AllocsPerRun(2, func() {
			if p.MulGo4(dst[:4*m], b, w) != nil {
				panic("mul")
			}
		}) != 0 {
			t.Fatal("temporary allocation")
		}
	})
}

func cutUnpack(t *testing.T, p *Cut4, a []int8, limit int) {
	t.Helper()
	var sets [][]uint16
	at := 0
	for _, n := range p.size {
		s := p.positions[at : at+int(n)]
		if n == 0 || int(n) > limit || int(s[len(s)-1])-int(s[0]) >= limit {
			t.Fatal("set span")
		}
		for i := 1; i < len(s); i++ {
			if s[i] <= s[i-1] {
				t.Fatal("unordered support")
			}
		}
		sets = append(sets, s)
		at += int(n)
	}
	if at != len(p.positions) {
		t.Fatal("trailing positions")
	}
	got := make([]int8, len(a))
	at, row := 0, 0
	for _, h := range p.headers {
		n := int((h &^ cutLast) >> 8)
		for _, u := range p.refs[at : at+n] {
			for _, x := range sets[u] {
				j := row*p.k + int(x)
				if got[j] != 0 || int8(h) == 0 {
					t.Fatal("duplicate position")
				}
				got[j] = int8(h)
			}
		}
		at += n
		if h&cutLast != 0 {
			row++
		}
	}
	if !slices.Equal(a, got) || at != len(p.refs) || row != p.m {
		t.Fatal("reconstruction")
	}
}

func TestCutLimits(t *testing.T) {
	k := 65536
	a := make([]int8, 3*k)
	for j := range k {
		a[j] = 1
		a[k+(j%2)*k+j] = -128
	}
	// Width 1 creates exactly 65,536 distinct singleton sets. Width 2
	// creates three distinct sets per pair and overflows the reference.
	p := TryCut4(a, 3, k, 1, true)
	if p == nil || len(p.size) != 65536 || len(p.refs) != 131072 || len(p.headers) != 3 ||
		p.refs[65535] != 65535 || TryCut4(a, 3, k, 2, false) != nil {
		t.Fatal("reference bound")
	}
	for _, bad := range [][3]int{{0, 4, 8}, {1, 0, 8}, {2, 4, 8}, {1, 4, 0}, {1, 4, 257}, {1, 65537, 8}} {
		if TryCut4(make([]int8, 4), bad[0], bad[1], bad[2], true) != nil {
			t.Fatal("invalid shape", bad)
		}
	}
	if (*Cut4)(nil).MulGo4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}
