package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestIndex(t *testing.T) {
	r := rand.New(rand.NewPCG(8910210, 577815))
	for _, k := range []int{1, 2, 7, 64, 65, 127, 129, 1024, 784, 6144, 131071} {
		const m = 11
		src, x := make([]int8, m*k), make([]int8, k)
		for j := range x {
			x[j] = int8(r.Uint32())
		}
		var flat, live int
		want := make([]int32, m)
		for i := range m {
			for start := 0; start < k; start += Width {
				n := min(Width, k-start)
				origin := int8(r.IntN(241) - 128)
				if origin == 0 {
					origin = -128
				}
				vary := n > 1 && (i == 2 || i > 2 && i < m-1 && r.IntN(2) == 0)
				if vary {
					live++
				} else if i == 0 || i == m-1 || i > 2 && r.IntN(2) == 0 {
					origin = 0
				} else {
					flat++
				}
				for j := range n {
					v := origin
					if vary {
						v += int8(j % 16)
					}
					src[i*k+start+j] = v
					want[i] += int32(v) * int32(x[start+j])
				}
			}
		}
		for off := 0; off <= 28; off += 4 {
			if k > 8192 && off != 28 {
				continue
			}
			a, err := PackIndex(src, m, k, off)
			if err != nil || a.Bytes() != 60+4*m+36*live+4*flat ||
				a.Offset() != off || a.Nonflat() != live || a.Flat() != flat {
				t.Fatal(k, off, err)
			}
			work, dst := make([]uint32, a.WorkLen()), make([]int32, m)
			for i := range work {
				work[i] = 0xabcddcba
			}
			if a.Right(x, work) != nil || a.Mul(dst, work) != nil || !slices.Equal(dst, want) {
				t.Fatal(k, off, dst, want)
			}
			if a.Right(x, work[1:]) != ErrShape || a.Right(x[1:], work) != ErrShape ||
				a.Mul(dst[1:], work) != ErrShape || a.Mul(dst, work[1:]) != ErrShape {
				t.Fatal("buffer checks")
			}
			if k == 784 && testing.AllocsPerRun(10, func() {
				a.Right(x, work)
				a.Mul(dst, work)
			}) != 0 {
				t.Fatal("indexed product allocated")
			}
		}
	}
	if _, err := PackIndex([]int8{1, 17}, 1, 2, 0); err != ErrSpan {
		t.Fatal(err)
	}
	if _, err := PackIndex([]int8{-128}, 1, 1, 7); err != ErrShape {
		t.Fatal(err)
	}
}
