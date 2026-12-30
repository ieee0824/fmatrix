package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestImplicitProfiles(t *testing.T) {
	rng := rand.New(rand.NewPCG(251, 700))
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			w := make([]int64, r+1)
			for i := range w {
				w[i] = int64(rng.Uint64())
			}
			w[r] = 1
			src := slices.Clone(w)
			p, err := CompileIntersection(k, src)
			if err != nil {
				t.Fatal(k, r, err)
			}
			clear(src)
			masks := layerMasks(k, r)
			n := len(masks)
			a := make([]int64, n*n)
			for i, u := range masks {
				for j, v := range masks {
					a[i*n+j] = w[bits.OnesCount(uint(u&^v))]
				}
			}
			if p.Order() != n || p.RetainedBytes() == 0 || p.Stats() != p.TransposeStats() {
				t.Fatal(k, r, p)
			}
			checkArithmetic(t, a, n, n, rng, p)
			x, work := make([]int64, n), make([]int64, p.WorkLen())
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			copy(work, x)
			want := reference(a, x, n, n, 1, false)
			if err := p.MulWorkspace(work); err != nil || !slices.Equal(work[:n], want) {
				t.Fatal(k, r, err)
			}
			if err := p.MulWorkspace(work[:len(work)-1]); err != ErrWork {
				t.Fatal(err)
			}
			if got := testing.AllocsPerRun(10, func() {
				if p.Mul(x, x, 1, work) != nil {
					panic("invalid")
				}
			}); got != 0 {
				t.Fatal(k, r, got)
			}
		}
	}
}

func TestImplicitBounds(t *testing.T) {
	for _, c := range []struct{ k, r int }{{0, 1}, {3, 2}, {9, -1}, {9, 0}, {math.MaxInt, 1}, {10000, 25}, {200, 90}} {
		if _, err := CompileIntersection(c.k, make([]int64, c.r+1)); err != ErrShape {
			t.Fatal(c, err)
		}
	}
	if err := (*Intersection)(nil).Mul(nil, nil, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
	p, err := CompileIntersection(32, make([]int64, 17))
	if bits.UintSize == 32 {
		if err != ErrShape {
			t.Fatal(err)
		}
		return
	}
	if err != nil || p.Order() != 601080390 || int64(p.WorkLen()) != 2448024030 || int64(p.Stats().Additions) != 60949133949 || p.RetainedBytes() > 512 {
		t.Fatal(err, p)
	}
	// This constructs only the description. The requested work and
	// output would be many GiB and are deliberately not allocated.
	t.Log("order, descriptor bytes, work words, arithmetic", p.Order(), p.RetainedBytes(), p.WorkLen(), p.Stats())
}
