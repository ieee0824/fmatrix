//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe)

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare at each input dictionary position, independent of the address
// chosen for that entry. Include dirty workspace and all signed int8 lanes.
func checkFoundPart(t *testing.T, terms []peelMask, k int, rank, duplicates int) {
	t.Helper()
	var p walshPart
	if !p.discover(terms, k) || p.rank != rank || p.ndups != duplicates {
		t.Fatalf("discovery rank=%d copies=%d expected %d/%d", p.rank, p.ndups, rank, duplicates)
	}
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
		if rest := foundTable(w[1:513], b, src, false); len(rest) != 0 || w[0] != 0xb6c53ba7 || w[513] != 0xb6c53ba7 {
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

func TestFoundWalshCoordinates(t *testing.T) {
	for rank := 0; rank <= 8; rank++ {
		z := make([]peelMask, 256)
		for i := range z {
			for col := range 116 {
				label := (col + 1) & ((1 << rank) - 1)
				if col < rank {
					label = 1 << col
				}
				if bits.OnesCount(uint(i&label))&1 != 0 {
					z[i].set(col)
				}
			}
		}
		z[0].set(127)
		z[1].set(126)
		z[129].set(126)
		checkFoundPart(t, z, 128, rank, 256-(1<<rank))
	}
	var p walshPart
	z := make([]peelMask, 256)
	for i := range z {
		z[i].set(i / 2)
	}
	checkFoundPart(t, z, 128, 0, 255)
	for i := range z {
		z[i] = peelMask{uint32(i)}
		if i < 3 {
			z[i].set(8)
		}
	}
	if p.discover(z, 128) {
		t.Fatal("rank 9")
	}
}

func checkFoundProduct(t *testing.T, a []int8, k, start int, expected bool) {
	t.Helper()
	m := len(a) / k
	before := slices.Clone(a)
	p, e := PackFoundWalsh(a, m, k, start)
	if e != nil || p.Transformed() != expected || !slices.Equal(a, before) {
		t.Fatal("plan", m, k, start, e, p.Transformed())
	}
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
			t.Fatal("answer", m, k, start, pass, e)
		}
	}
	if !slices.Equal(orig, p.data) || dst[0] != 43 || dst[len(dst)-1] != -99 || w[0] != 332 || w[len(w)-1] != 254 {
		t.Fatal("overrun or changed plan")
	}
	if p.Mul4(dst[1:len(dst)-1], b, w[:p.WorkLen4()-1]) != ErrShape || p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[1:len(dst)-1], b[:k], w) != ErrShape {
		t.Fatal("sizes")
	}
}

func TestFoundWalshProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 62))
	for _, k := range []int{16, 32, 64, 128} {
		for _, m := range []int{511, 1025, 4096} {
			a := make([]int8, m*k)
			for i := range m {
				x, y := byte(g.Uint32()), byte(g.Uint32())
				if i < 256 {
					x, y = byte(i), 0
				} else if i < 511 {
					x, y = 0, byte(i-255)
				}
				for j := range k {
					code := x
					if j >= k/2 {
						code = y
					}
					l := j % (k / 2)
					label := byte(31*l + 71)
					if l < 8 {
						label = 1 << l
					}
					a[i*k+j] = int8(bits.OnesCount8(code&label) & 1)
				}
			}
			checkFoundProduct(t, a, k, 0, true)
		}
	}
	checkFoundProduct(t, make([]int8, 128), 128, 0, false)
	a := make([]int8, 512*128)
	for i := range a {
		a[i] = int8(g.Uint32() & 1)
	}
	checkFoundProduct(t, a, 128, 7, false)
	a[len(a)-1] = -1
	if _, e := PackFoundWalsh(a, 512, 128, 16); e != ErrShape {
		t.Fatal("invalid matrix")
	}
	for _, s := range []int{-1, 128} {
		if _, e := PackFoundWalsh(a, 512, 128, s); e != ErrShape {
			t.Fatal("start")
		}
	}
}

func TestFoundWalshGridAnchors(t *testing.T) {
	for _, parity := range []bool{false, true} {
		var legend gridLegend
		makeGrid(&legend, parity)
		a := make([]int8, 0, 511*128)
		for _, side := range [][]peelMask{legend.left[:], legend.right[1:]} {
			for _, v := range side {
				for k := range 128 {
					a = append(a, int8(v.bit(k)))
				}
			}
		}
		checkFoundProduct(t, a, 128, 16, true)
		checkFoundControls(t, a, 128, 16)
	}
}

// The two control readers must preserve all 2*m byte addresses.
// Use dictionary orders which need not agree with a generator's labels.
func checkFoundControls(t *testing.T, a []int8, k, start int) {
	t.Helper()
	m := len(a) / k
	base, err := PackFoundWalsh(a, m, k, start)
	if err != nil || !base.Transformed() {
		t.Fatal("expected transform")
	}
	old, err := PackFoundDirect(a, m, k, start)
	if err != nil || !slices.Equal(old.data[old.Bytes()-2*m:], base.data[:2*m]) {
		t.Fatal("addresses", err)
	}
	scalar, err := PackFoundScalar(a, m, k, start)
	if err != nil || !scalar.scalar || !slices.Equal(scalar.data, base.data) {
		t.Fatal("scalar plan", err)
	}
	dst := make([]int32, 4*m)
	w := make([]uint32, max(old.WorkLen4(), 1024)+1)
	for shift := range 3 {
		b := make([]int8, 4*k+shift)[shift:]
		for i := range b {
			b[i] = int8(129*shift + 99*i)
		}
		gold := reference(a, b, m, k)
		if old.Mul4(dst, b, w[shift%2:]) != nil || !slices.Equal(dst, gold) {
			t.Fatal("direct")
		}
		clear(dst)
		if scalar.Mul4(dst, b, w[(shift+1)%2:]) != nil || !slices.Equal(dst, gold) {
			t.Fatal("scalar")
		}
		clear(dst)
		if base.Mul4(dst, b, w[shift%2:]) != nil || !slices.Equal(dst, gold) {
			t.Fatal("fast")
		}
	}
}

func TestFoundWalshPermute(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 16384))
	var legend gridLegend
	for _, parity := range []bool{false, true} {
		makeGrid(&legend, parity)
		for range 8 {
			order := g.Perm(511)
			left := make([]int, 128)
			start := g.IntN(128)
			// Put a full spanning set from one side first. Shuffle
			// the rest independently, including the mixed columns.
			for i := range left {
				left[i] = i
			}
			first := 30
			if parity {
				first = 59
				for i := range left {
					left[i] = (i + 10) % 128
				}
			}
			g.Shuffle(first, func(i, j int) { left[i], left[j] = left[j], left[i] })
			g.Shuffle(128-first, func(i, j int) { i += first; j += first; left[i], left[j] = left[j], left[i] })
			a := make([]int8, 128*511)
			for i, id := range order {
				var v peelMask
				if id < 256 {
					v = legend.left[id]
				} else {
					v = legend.right[id-255]
				}
				for j, c := range left {
					a[i*128+(j+start)%128] = int8(v.bit(c))
				}
			}
			checkFoundControls(t, a, 128, start)
		}
	}
	if _, err := PackFoundDirect(make([]int8, 128), 1, 128, 0); err != ErrShape {
		t.Fatal("incomplete")
	}
}
