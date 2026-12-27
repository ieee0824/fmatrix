//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkBitCuts(t *testing.T, a []int8, m, k int, mode BitCutMode) *BitCutPlan {
	t.Helper()
	p, err := PackSuffixes(a, m, k, mode)
	if err != nil {
		t.Fatal(err)
	}
	seen := make([]bool, k)
	ng := p.Groups()
	if ng < 1 || ng > k/8 {
		t.Fatal("group count")
	}
	at := stripHeader + 4*ng
	peak, keys := 0, 0
	for j := range ng {
		pos := stripHeader + j*4
		width, off, q := int(p.data[pos]), int(p.data[pos+2]), int(p.data[pos+3])+1
		size := (width + 7) / 8
		if width < 1 || off+q > 256 || (mode == SuffixEdge8 && width%8 != 0) {
			t.Fatal("header")
		}
		peak = max(peak, size)
		keys += q
		for _, g := range p.data[at : at+width] {
			if seen[g] {
				t.Fatal("duplicate column")
			}
			seen[g] = true
		}
		at += 8 * size
		for v := range q {
			if width%8 != 0 && p.data[at+(v+1)*size-1]>>(width%8) != 0 {
				t.Fatal("padding")
			}
		}
		at += size * q
	}
	if p.Bytes() != at+m*ng || p.MaxWidth() != peak || p.WorkLen4() != 64*peak+2*int(binary.LittleEndian.Uint16(p.data[3:])) || p.WorkLen4() < 64*peak+2*keys {
		t.Fatal("accounting")
	}
	for j, x := range a {
		if x != 0 && !seen[j%k] {
			t.Fatal("missing column")
		}
	}
	b := make([]int8, k*4)
	out := make([]int32, m*4+1)
	scratch := make([]uint32, p.WorkLen4()+1)
	w, dst := scratch[:len(scratch)-1], out[:len(out)-1]
	saved := slices.Clone(p.data)
	for trial := range 3 {
		for j := range b {
			b[j] = [3]int8{-128, 127, int8(j*37 + j/5)}[trial]
		}
		wantB := slices.Clone(b)
		for j := range scratch {
			scratch[j] = 0xbadcafe
		}
		for j := range out {
			out[j] = 0x56ff
		}
		if testing.AllocsPerRun(2, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("shape")
			}
		}) != 0 {
			t.Fatal("product allocation")
		}
		if scratch[len(w)] != 0xbadcafe || out[len(dst)] != 0x56ff || !slices.Equal(b, wantB) || !slices.Equal(saved, p.data) {
			t.Fatal("overrun or mutation")
		}
		for i := range m {
			for d := range 4 {
				var x int32
				for j, v := range a[k*i : k*(i+1)] {
					x += int32(v) * int32(b[4*j+d])
				}
				if dst[4*i+d] != x {
					t.Fatalf("mode %d [%d,%d] got %d want %d", mode, i, d, dst[4*i+d], x)
				}
			}
		}
	}
	if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[1:], w) != ErrShape || p.Mul4(dst, b, w[1:]) != ErrShape {
		t.Fatal("length")
	}
	return p
}

func TestBitCutProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(20261228, 113))
	for n := 1; n <= 16; n++ {
		m, k := 512, 8*n
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = int8((i >> (j % 9)) & 1)
			}
		}
		if got := checkBitCuts(t, a, m, k, SuffixLive).Groups(); got != n {
			t.Fatal("9-bit pattern", got)
		}
		for j := range a {
			a[j] = int8((j / k >> (j % 8)) & 1)
		}
		if p := checkBitCuts(t, a, m, k, SuffixLive); p.Groups() != 1 || p.MaxWidth() != n {
			t.Fatal("wide mask")
		}
		for j := range a {
			if j%k%23 < 11 {
				a[j] = 0
			} else {
				a[j] = int8(r.IntN(2))
			}
		}
		for x := SuffixEdge8; x <= SuffixLong; x++ {
			checkBitCuts(t, a, m, k, x)
		}
	}
}

func TestBitCutPermutation(t *testing.T) {
	// All combinations of ten binary attributes, a repeated pattern
	// within every three bits. The byte boundaries split dependencies.
	for _, m := range []int{1, 127, 257, 1024} {
		a := make([]int8, m*128)
		for x := SuffixEdge8; x <= SuffixLong; x++ {
			checkBitCuts(t, a, m, 128, x)
		}
		for i := range m {
			for j := range 30 {
				a[128*i+j] = int8(i >> (j / 3) & 1)
			}
		}
		for x := SuffixEdge8; x <= SuffixLong; x++ {
			checkBitCuts(t, a, m, 128, x)
		}
	}
}

func TestBitCutErrors(t *testing.T) {
	if (*BitCutPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
	a := make([]int8, 128)
	for _, n := range []int8{-1, 2, 127} {
		a[127] = n
		if _, err := PackSuffixes(a, 1, 128, SuffixLive); err != ErrShape {
			t.Fatal(n)
		}
	}
	a[127] = 0
	for _, v := range [][3]int{{0, 128, 0}, {1, 128, 4}, {2, 128, 0}, {1, 127, 0}, {0, 0, 0}, {1, 136, 0}} {
		if _, err := PackSuffixes(a, v[0], v[1], BitCutMode(v[2])); err != ErrShape {
			t.Fatal(v)
		}
	}
}
