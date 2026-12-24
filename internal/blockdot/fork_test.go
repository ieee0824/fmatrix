package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/colpair"
)

func TestFork(t *testing.T) {
	rng := rand.New(rand.NewPCG(991189, 245))
	for _, k := range []int{1, 2, 3, 7, 9, 13, 14, 15, 16, 17, 31, 65, 129, 1025, 32767, 32768} {
		m := 47
		if k >= 1024 {
			m = 7
		}
		a, x := make([]int8, m*k), make([]int8, k)
		for j := range k {
			a[j] = int8(rng.Uint32()) | 1
		}
		for j := k; j < len(a); j++ {
			if rng.IntN(4) < 2 {
				a[j] = int8(rng.Uint32())
			}
		}
		for _, o := range []colpair.Order{colpair.Adjacent, colpair.SmallFirst, colpair.Refine} {
			base, err := PackShared(a, m, k, o)
			if err != nil {
				t.Fatal(k, o, err)
			}
			for _, price := range []colpair.Cost{{Width: 1, Batch: 1, Item: 1}, {Width: 8, Batch: 35, Item: 7}} {
				src := slices.Clone(a)
				q, f, e := PackFork(src, m, k, o, price)
				clear(src)
				if e != nil || q.WorkLen() != base.WorkLen() || q.Bytes() != base.Bytes()-4*int(f.Saved) ||
					q.Records() != base.Records()-int(f.Saved) {
					t.Fatal(k, o, f, e)
				}
				buf := make([]uint32, q.WorkLen()+1)
				dst := make([]int32, m+1)
				buf[len(buf)-1], dst[m] = 76, 49
				for z := 0; z < 3; z++ {
					for j := range x {
						x[j] = int8(rng.Uint32())
					}
					want := make([]int32, m)
					for j, v := range a {
						want[j/k] += int32(v) * int32(x[j%k])
					}
					if q.Right(x, buf) != nil || q.Mul(dst[:m], buf) != nil || dst[m] != 49 ||
						buf[q.WorkLen()] != 76 || !slices.Equal(dst[:m], want) {
						t.Fatal(k, o, f, e, dst, want)
					}
				}
			}
		}
	}
}

func TestForkCopiesCenterOnlyOnce(t *testing.T) {
	// Center is the original singleton, used alone, with either or
	// both leaves, or not used at all. Include every three-bit mask.
	a := []int8{
		-128, 0, -1, 127, 0, -128, 0, 42, -1, 0, -1, -128,
		0, 0, 127, -128, -1, -1, 0, 0, 0, -1, 53, 0, -1, 0, 0, 0, 1, 0,
	}
	c := colpair.Cost{Width: 1, Batch: 1, Item: 1}
	q, f, e := PackFork(a, 10, 3, colpair.Adjacent, c)
	if e != nil || f.Saved != 3 || f.Center != 2 || q.WorkLen() != 2 {
		t.Fatal(f, e)
	}
	x := []int8{-128, 127, -57}
	out := make([]int32, 10)
	buf := make([]uint32, 2)
	if q.Right(x, buf) != nil || q.Mul(out, buf) != nil {
		t.Fatal("operation")
	}
	for i, v := range out {
		var w int32
		for j, y := range x {
			w += int32(y) * int32(a[3*i+j])
		}
		if v != w {
			t.Fatal(i, v, w)
		}
	}
	if _, _, err := PackFork(make([]int8, 32769), 1, 32769, colpair.Adjacent, c); err != ErrShape {
		t.Fatal("width")
	}
}
