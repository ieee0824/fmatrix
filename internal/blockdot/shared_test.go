package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/colpair"
)

func TestShared(t *testing.T) {
	rng := rand.New(rand.NewPCG(82772, 939))
	const m = 7
	for _, k := range []int{1, 2, 3, 6, 7, 8, 9, 10, 17, 63, 64, 128, 784, 32767, 32768, 32769, 65537, 131071} {
		a := make([]int8, m*k)
		for i := 1; i < m; i++ {
			for j := range k {
				if i > 1 && rng.IntN(i) != 0 {
					continue
				}
				a[i*k+j] = int8(rng.Uint32()) | 1
			}
		}
		for _, order := range []colpair.Order{colpair.Adjacent, colpair.SmallFirst, colpair.Refine} {
			src := slices.Clone(a)
			q, err := PackShared(src, m, k, order)
			clear(src)
			w := (k + 1) / 2
			g := (w + pairEntries - 1) / pairEntries
			if err != nil || q.WorkLen() != w || q.Bytes() != 4*(2*w+m*g+q.Records()) {
				t.Fatal(k, order, err)
			}
			buf := make([]uint32, w+1)
			x := make([]int8, k)
			dst := make([]int32, m+1)
			buf[w], dst[m] = 0xabcddcba, 13
			for trial := 0; trial < 3; trial++ {
				for j := range x {
					x[j] = int8(rng.Uint32())
				}
				want := make([]int32, m)
				for i, v := range a {
					want[i/k] += int32(v) * int32(x[i%k])
				}
				for i := range m {
					dst[i] = -1
				}
				if q.Right(x, buf) != nil || q.Mul(dst[:m], buf) != nil || dst[m] != 13 ||
					buf[w] != 0xabcddcba || !slices.Equal(dst[:m], want) {
					t.Fatalf("k %d order %d got %v want %v", k, order, dst, want)
				}
				if k%2 == 1 && buf[w-1]>>16 != 0 {
					t.Fatal("padding")
				}
			}
			if q.Right(x[1:], buf) != ErrShape || q.Right(x, buf[2:]) != ErrShape ||
				q.Mul(dst, buf) != ErrShape || q.Mul(dst[:m], buf[2:]) != ErrShape {
				t.Fatal("shape")
			}
			if k == 784 && testing.AllocsPerRun(4, func() { q.Right(x, buf); q.Mul(dst[:m], buf) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestSharedDomain(t *testing.T) {
	for _, x := range [][3]int{{0, 1, 0}, {1, 0, 0}, {2, 2, 0}, {1, 3, 0}, {1, 1, 255}, {1, 131072, 1}} {
		if _, err := PackShared([]int8{1}, x[0], x[1], colpair.Order(x[2])); err != ErrShape {
			t.Fatal(x)
		}
	}
	a := make([]int8, 131071)
	q, err := PackShared(a, 1, len(a), colpair.Refine)
	out := []int32{3}
	if err != nil || q.WorkLen() != 0 || q.Bytes() != 0 || q.Right(a, nil) != nil || q.Mul(out, nil) != nil || out[0] != 0 {
		t.Fatal("zero")
	}
	for i := range a {
		a[i] = -128
	}
	q, err = PackShared(a, 1, len(a), colpair.SmallFirst)
	buf := make([]uint32, (len(a)+1)/2)
	if err != nil || q.Right(a, buf) != nil || q.Mul(out, buf) != nil || out[0] != 131071*128*128 {
		t.Fatal("extreme", out)
	}
}
