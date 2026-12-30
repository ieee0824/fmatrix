//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe)

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare at each input dictionary position, independent of the address
// chosen for that entry. Include dirty workspace and all signed int8 lanes.
func checkMendPart(t *testing.T, terms []peelMask, k int, rank, duplicates int) {
	t.Helper()
	var p mendPart
	if !p.discoverAt(terms, k, 0) || p.rank != rank || p.ndups != duplicates {
		t.Fatalf("discovery rank=%d copies=%d expected %d/%d", p.rank, p.ndups, rank, duplicates)
	}
	checkFittedPart(t, terms, k, &p)
}

func checkFittedPart(t *testing.T, terms []peelMask, k int, p *mendPart) {
	t.Helper()
	before := slices.Clone(terms)
	src := make([]byte, p.size())
	p.encode(src)
	var slots [256]bool
	for _, v := range p.keys[:len(terms)] {
		if slots[v] {
			t.Fatalf("duplicate output address %d", v)
		}
		slots[v] = true
	}
	w := make([]uint32, 514)
	b := make([]int8, 4*k)
	for turn := range 3 {
		for i := range w {
			w[i] = 0xb6c53ba7
		}
		for i := range b {
			b[i] = int8(i*59 + turn*73)
			if turn == 1 {
				b[i] = -128
			}
			if turn == 2 {
				b[i] = 127
			}
		}
		if rest := mendTable(w[1:513], b, src, false); len(rest) != 0 || w[0] != 0xb6c53ba7 || w[513] != 0xb6c53ba7 {
			t.Fatal("table bounds")
		}
		for i, r := range terms {
			v := roundEntry(w[1:], int(p.keys[i]))
			for j := range 4 {
				x := 0
				for col := range k {
					if r.bit(col) != 0 {
						x += int(b[4*col+j])
					}
				}
				if int(int16(v>>(16*j))) != x {
					t.Fatal("entry", i, j, v, x)
				}
			}
		}
	}
	if !slices.Equal(terms, before) {
		t.Fatal("changed input")
	}
}

func checkMendProduct(t *testing.T, a []int8, k, start int, expected bool) {
	t.Helper()
	m := len(a) / k
	before := slices.Clone(a)
	p, e := PackMendWalsh(a, m, k, start)
	if e != nil || p.Transformed() != expected || !slices.Equal(a, before) {
		t.Fatal("plan", m, k, start, e, p.Transformed())
	}
	checkFittedProduct(t, a, k, p)
}

func checkFittedProduct(t *testing.T, a []int8, k int, p *MendWalshPlan) {
	t.Helper()
	m := len(a) / k
	orig := slices.Clone(p.data)
	dst, b := make([]int32, 4*m+2), make([]int8, 4*k)
	dst[0], dst[len(dst)-1] = 43, -99
	w := make([]uint32, p.WorkLen4()+2)
	w[0], w[len(w)-1] = 332, 254
	for pass := range 3 {
		for i := range b {
			b[i] = int8(i*155 + 37)
			if pass == 1 {
				b[i] = -128
			}
			if pass == 2 {
				b[i] = 127
			}
		}
		if e := p.Mul4(dst[1:len(dst)-1], b, w[1:len(w)-1]); e != nil || !slices.Equal(dst[1:len(dst)-1], reference(a, b, m, k)) {
			t.Fatal("answer", m, k, pass, e)
		}
	}
	if !slices.Equal(orig, p.data) || dst[0] != 43 || dst[len(dst)-1] != -99 || w[0] != 332 || w[len(w)-1] != 254 {
		t.Fatal("overrun or changed plan")
	}
	if p.Mul4(dst[1:len(dst)-1], b, w[:p.WorkLen4()-1]) != ErrShape || p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[1:len(dst)-1], b[:k], w) != ErrShape {
		t.Fatal("sizes")
	}
}

func TestMendWalshDuplicateCorrections(t *testing.T) {
	for r := 0; r <= 8; r++ {
		z := make([]peelMask, 256)
		for i := range z {
			for j := range 128 {
				l := ((j*117 + 15) & ((1 << r) - 1))
				if j < r {
					l = 1 << j
				}
				v := bits.OnesCount(uint(i&l)) & 1
				if j >= r && (i == j || i == j+128) {
					v ^= 1
				}
				if v != 0 {
					z[i].set(j)
				}
			}
		}
		checkMendPart(t, z, 128, r, 256-(1<<r))
		var p mendPart
		if !p.discoverAt(z, 128, 0) || p.ndown+p.nextra != 2*(128-r) {
			t.Fatal("discarded corrections", r, p.ndown, p.nextra)
		}
	}
}

func TestMendWalshProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 6301))
	const m, k = 2049, 128
	for _, start := range []int{0, 16, 63, 127} {
		for errors := 0; errors <= 3; errors++ {
			a := make([]int8, m*k)
			for i := range m {
				x, y := int(g.Uint32()&255), int(g.Uint32()&255)
				if i < 256 {
					x, y = i, 0
				} else if i < 511 {
					x, y = 0, i-255
				}
				for side, u := range []int{x, y} {
					for j := range 64 {
						label := (j*13 + 71 + side*18) & 255
						if j < 8 {
							label = 1 << j
						}
						bit := bits.OnesCount(uint(u&label)) & 1
						if j >= 8 && u > 0 && (u+j*29+side*13)%255 < errors {
							bit ^= 1
						}
						a[i*k+(start+side*64+j)%128] = int8(bit)
					}
				}
			}
			checkMendProduct(t, a, k, start, errors <= 2)
			if errors == 1 {
				p, err := PackFoundWalsh(a, m, k, start)
				if err != nil || p.Transformed() {
					t.Fatal("baseline was expected to fall back")
				}
			}
		}
	}
	checkMendProduct(t, make([]int8, 128), 128, 0, false)
	a := make([]int8, 128)
	a[0] = -1
	if _, e := PackMendWalsh(a, 1, 128, 0); e != ErrShape {
		t.Fatal("invalid matrix")
	}
	for _, s := range []int{-1, 128} {
		if _, e := PackMendWalsh(a, 1, 128, s); e != ErrShape {
			t.Fatal("invalid start")
		}
	}
}
