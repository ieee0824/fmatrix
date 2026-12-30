//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBundleRelease(t *testing.T) {
	// A=2 has one double, B=7 can serve the released rows. Their
	// original B codes coincide: both slots must store the same pair.
	const m = 40
	var s relayBuild
	s.drop, s.zero, s.events = 2, 0, m
	for j, q := range []int{242, 246, 64} {
		s.groups[j] = peelTable{terms: make([]peelMask, q), code: make([]byte, m)}
	}
	for i := range m {
		s.groups[0].code[i] = byte(i + 1)
		s.groups[1].code[i] = byte(i + 1)
		s.groups[2].code[i] = 1
		if i < 2 {
			s.groups[0].code[i] = 2
		}
		if i < 15 {
			s.groups[1].code[i] = 7
		}
	}
	s.bundle(3, make([]peelMask, m), BundleBest)
	if len(s.links[0].extra) != 0 || len(s.links[1].extra) != 10 || s.events != 18 {
		t.Fatal(s.links[0].extra, s.links[1].extra, s.events)
	}
	if !slices.Equal(s.links[1].extra[:3], []uint16{263, 263, 263}) ||
		s.groups[0].code[0] != 2 || s.groups[1].code[0] != 247 || s.groups[1].code[1] != 248 {
		t.Fatal("restored codes or singleton duplicates")
	}
}

func TestBundleProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(7301, 510))
	for trial := range 100 {
		k := 8 * (1 + trial%16)
		m := 257 + rng.IntN(920)
		if trial == 0 {
			m = 1
		}
		if trial == 99 {
			m, k = 65536, 16
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range b {
			b[j] = []int8{-128, 127, int8(rng.Uint32()), int8(rng.Uint32())}[j&3]
		}
		for row := range m {
			for col := 0; col < k; col += 8 {
				x := 1 + rng.IntN(150+(trial+col)%106)
				if col == k-8 && row%4 != 0 {
					x = 0
				}
				if m == 65536 {
					x = row >> (8 - col)
				}
				for bit := range 8 {
					a[row*k+col+bit] = int8(x >> bit & 1)
				}
			}
		}
		left := slices.Clone(a)
		want := relayDirect(a, b, m, k)
		start := 0
		if trial%2 != 0 && m != 65536 {
			start = rng.IntN(k)
		}
		for mode := BundleFill; mode <= BundleBest; mode++ {
			p, err := PackBundle(a, m, k, start, mode)
			if err != nil || !slices.Equal(a, left) {
				t.Fatal(trial, mode, err)
			}
			before := slices.Clone(p.data)
			w, dst := make([]uint32, p.WorkLen4()+1), make([]int32, 4*m+1)
			w[len(w)-1], dst[4*m] = 42, -43
			if p.Mul4(dst[:4*m], b, w) != nil || !slices.Equal(dst[:4*m], want) ||
				dst[4*m] != -43 || w[len(w)-1] != 42 || !slices.Equal(p.data, before) {
				t.Fatal("product", trial, mode)
			}
			if trial == 99 && testing.AllocsPerRun(2, func() { _ = p.Mul4(dst[:4*m], b, w) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
	a := make([]int8, 16)
	for _, p := range []struct {
		m, k, start int
		mode        BundleMode
	}{
		{0, 16, 0, 0}, {1, 16, -1, 0}, {1, 16, 16, 0}, {1, 16, 0, 4}, {1, 9, 0, 0}} {
		if _, e := PackBundle(a, p.m, p.k, p.start, p.mode); e != ErrShape {
			t.Fatal(p, e)
		}
	}
	a[1] = -1
	if _, e := PackBundle(a, 1, 16, 0, BundleBest); e != ErrShape {
		t.Fatal("binary input")
	}
}
