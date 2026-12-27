//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func anchorRows(xs []uint64, k int) []int8 {
	a := make([]int8, k*len(xs))
	for i, x := range xs {
		for j := range k {
			a[k*i+j] = int8(x>>j) & 1
		}
	}
	return a
}

func TestAnchorLimits(t *testing.T) {
	for _, mode := range []AnchorMode{AnchorFixed, AnchorFull, AnchorDense} {
		a := make([]int8, 8)
		p, state, err := PackAnchor(a, 1, 8, mode)
		if err != nil || state != AnchorSingle || p.Groups() != 1 {
			t.Fatal(state, err)
		}
		checkPeelPlan(t, a, 1, 8, p)
		a[6] = -1
		if _, _, err := PackAnchor(a, 1, 8, mode); err != ErrShape {
			t.Fatal("binary")
		}
		if _, _, err := PackAnchor(a, 0, 16, mode); err != ErrShape {
			t.Fatal("m")
		}
	}
	if _, _, err := PackAnchor(make([]int8, 8), 1, 8, AnchorDense+1); err != ErrShape {
		t.Fatal("mode")
	}
	xs := make([]uint64, 65536)
	for i := range xs {
		xs[i] = uint64(i)
	}
	a := anchorRows(xs, 16)
	p, state, err := PackAnchor(a, len(xs), 16, AnchorDense)
	if err != nil || state != AnchorMajority || p.Groups() != 2 {
		t.Fatal("last link", state, err)
	}
	checkPeelPlan(t, a, len(xs), 16, p)
}

func TestAnchorEmptyAndOverfull(t *testing.T) {
	var values []uint64
	for i := range 257 {
		values = append(values, uint64(i)<<8)
	}
	a := anchorRows(values, 24)
	for _, mode := range []AnchorMode{AnchorFull, AnchorDense} {
		p, status, err := PackAnchor(a, len(values), 24, mode)
		if err != nil || status != AnchorImpossible || p.Groups() != 3 {
			t.Fatal(mode, status, err)
		}
		checkPeelPlan(t, a, len(values), 24, p)
	}
	// Two 256-element residual dictionaries with incompatible variable
	// bits. The majority candidates are all zero, but their union overflows.
	values = nil
	for i := range 256 {
		values = append(values, uint64(i)<<8, uint64(i)<<16|1)
	}
	a = anchorRows(values, 24)
	control, _, err := PackAnchor(a, len(values), 24, AnchorFixed)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []AnchorMode{AnchorFull, AnchorDense} {
		p, status, err := PackAnchor(a, len(values), 24, mode)
		if err != nil || status != AnchorImpossible || !slices.Equal(control.data, p.data) {
			t.Fatal("unsafe commit", mode, status, err)
		}
		checkPeelPlan(t, a, len(values), 24, p)
	}
}

func TestAnchorStrictMajority(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 1920))
	for _, s := range []int{0, 1, 2, 32, 85, 86} {
		var words []uint64
		for x := range 18 {
			if x == 17 {
				x = 255
			}
			for y := range 256 {
				if s == 0 && x != 255 && y == x || s > 0 && (y-x)&255 < s {
					continue
				}
				v := uint64(x | y<<8)
				if y != 0 {
					v |= 1 << 16
				}
				for j := 1; j <= 16; j++ {
					if x == j || y == j {
						v |= 1 << (16 + j)
					}
				}
				words = append(words, v)
			}
		}
		// Deliberately skew multiplicities: majority counts MUST use
		// distinct residuals, not all input occurrences.
		words = append(words, slices.Repeat(words[200:201], 555)...)
		rng.Shuffle(len(words), func(i, j int) { words[i], words[j] = words[j], words[i] })
		a := anchorRows(words, 40)
		keep := slices.Clone(a)
		fixed, _, err := PackAnchor(a, len(words), 40, AnchorFixed)
		if err != nil || fixed.Groups() < 3 {
			t.Fatal("control", s, err)
		}
		for _, mode := range []AnchorMode{AnchorFull, AnchorDense} {
			p, out, err := PackAnchor(a, len(words), 40, mode)
			if err != nil || !slices.Equal(a, keep) {
				t.Fatal("input", err)
			}
			expect := AnchorUnknown
			if mode == AnchorDense && s <= 85 {
				expect = AnchorMajority
			} else if s == 0 {
				expect = AnchorSaturated
			}
			if out != expect {
				t.Fatal("classification", s, mode, out, expect)
			}
			if out == AnchorUnknown {
				if !slices.Equal(p.data, fixed.data) {
					t.Fatal("fallback")
				}
			} else if p.Groups() != 2 {
				t.Fatal("two tables", out)
			}
			checkPeelPlan(t, a, len(words), 40, p)
		}
	}
}

func TestAnchorMixedTriples(t *testing.T) {
	var words []uint64
	for x := range 256 {
		for y := range 256 {
			if x&y != 0 {
				continue
			}
			v := uint64(x)
			for j := range 8 {
				triple := (y>>j)&1 | ((255-y)>>j)&1<<1 | ((x+y)>>j)&1<<2
				v |= uint64(triple) << (8 + 3*j)
			}
			words = append(words, v)
		}
	}
	if len(words) != 6561 {
		t.Fatal(len(words))
	}
	a := anchorRows(words, 32)
	for _, mode := range []AnchorMode{AnchorFixed, AnchorFull, AnchorDense} {
		p, out, err := PackAnchor(a, len(words), 32, mode)
		if err != nil {
			t.Fatal(err)
		}
		if mode == AnchorFixed && p.Groups() != 3 || mode != AnchorFixed && (p.Groups() != 2 || out != AnchorSaturated) {
			t.Fatal(mode, out, p.Groups())
		}
		checkPeelPlan(t, a, len(words), 32, p)
	}
}

func TestAnchorTie(t *testing.T) {
	// The reference lacks the all-zero shift. The smaller of two
	// equal-weight shifts is chosen irrespective of insertion order.
	var p, d anchorDict
	d.lookup(peelMask{0}, true)
	for _, v := range []uint32{7, 4, 2, 3} {
		p.lookup(peelMask{v << 8}, true)
	}
	got, ok := anchorVote(&p, &d, peelMask{7 << 8})
	if !ok || got != (peelMask{2 << 8}) {
		t.Fatal(got, ok)
	}
}
