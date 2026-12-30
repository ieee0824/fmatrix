package factorgrid

import (
	"math/bits"
	"testing"
)

func TestCenterSubsets(t *testing.T) {
	for _, e := range centerSamples(420) {
		for _, m := range []CenterMethod{CenterExpand, CenterBuckets} {
			e.compile(t, m)
		}
	}
	// More than N^2 occurrences of a common point. Test both the
	// crowded-subset table and a sparse child of a crowded prefix.
	x := []uint64{0}
	for i := 1; i < 512; i++ {
		if bits.OnesCount(uint(i)) <= 4 {
			x = append(x, uint64(i))
		}
	}
	for _, pair := range [][2]uint64{{0, 0}, {31, 499}, {511, 123}} {
		e := centerExample{p: pair[0], q: pair[1], f: centerProfile()}
		for i, v := range x {
			e.x = append(e.x, v^e.p)
			if i%3 != 1 {
				e.y = append(e.y, v^e.q)
			}
		}
		for _, m := range []CenterMethod{CenterExpand, CenterBuckets} {
			p := e.compile(t, m)
			l := p.Compiled()
			if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, m, l); err != nil {
				t.Fatal(l, err)
			}
			l.Visits--
			if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, m, l); err != ErrCenterLimit {
				t.Fatal("capacity", m, err)
			}
		}
	}
}

func TestCenterLargePrivate(t *testing.T) {
	const full = ^uint64(0)
	// A large unilateral change can be removed after its offset has
	// been recorded. Enumerating all unprojected subsets must fail early.
	e := centerExample{[]uint64{full, full - 1, 0}, []uint64{0, 3}, 0, 0, centerProfile()}
	e.compile(t, CenterExpand)
	if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, CenterBuckets, CenterLimits{}); err != ErrCenterLimit {
		t.Fatal("unprojected", err)
	}
	for _, s := range []int{28, 32, 63, 64} {
		x := []uint64{uint64(1)<<s - 1}
		for _, m := range []CenterMethod{CenterExpand, CenterBuckets} {
			if _, err := CompileCentered(x, x, 0, 0, e.f, m, CenterLimits{Visits: linearMax}); err != ErrCenterLimit {
				t.Fatal("overrun", s, m, err)
			}
		}
	}
}

func TestCenterBucketDegrees(t *testing.T) {
	// Includes oversized labels, empty residuals and each of the
	// degree intervals 1, 2, 3..4, 5..8, 9..16.
	for _, p := range []uint64{0, 31, 511, 1023} {
		q := p ^ 0x5a5
		e := centerExample{p: p, q: q, f: centerProfile()}
		for s := 0; s <= 14; s++ {
			v := uint64(1)<<s - 1
			e.x = append(e.x, p^v)
			e.y = append(e.y, q^v, q^(v<<1))
		}
		e.compile(t, CenterExpand)
		e.compile(t, CenterBuckets)
	}
}
