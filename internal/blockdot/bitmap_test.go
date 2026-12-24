package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestBitPosition(t *testing.T) {
	for i := 0; i < 32*Width; i++ {
		in := make([]int8, 32*Width)
		in[i] = -128
		for _, src := range [][]int8{in, in[:i+1]} {
			if got := blockMask(src); got != uint32(1<<31)>>(i/Width) {
				t.Fatalf("position %d, length %d: %08x", i, len(src), got)
			}
		}
		if _, err := PackBitmap(in[:i+1], 1, i+1, Blocks4); err != ErrSpan {
			t.Fatalf("invalid position %d: %v", i, err)
		}
	}
}

func TestBitmap(t *testing.T) {
	r := rand.New(rand.NewPCG(70271, 341115))
	const m = 5
	for _, k := range []int{1, 7, 16, 17, 63, 64, 65, 127, 128, 129, 784, 1985, 2047, 2048, 2049, 2113, 4096, 4097, 8192, 131071} {
		for mis := range 4 {
			for _, kind := range []BitKind{View8, Blocks8, Blocks4} {
				x := make([]int8, k+mis)[mis:]
				a := make([]int8, k*m+mis)[mis:]
				want := make([]int32, m)
				for j := range x {
					x[j] = int8(r.Uint32())
				}
				used := 0
				for i := range m {
					for j := 0; j < k; j += Width {
						if i == 0 || i == 1 && j != 0 || i == 2 && j+Width < k || i == 3 && r.Uint32()%2 == 0 {
							continue
						}
						used++
						for t := j; t < min(k, j+Width); t++ {
							v := int8(r.Uint32())
							if kind == Blocks4 {
								v = int8(r.IntN(16) - 8)
							}
							if t == j {
								v = -8
							}
							a[i*k+t] = v
							want[i] += int32(v) * int32(x[t])
						}
					}
				}
				q, err := PackBitmap(a, m, k, kind)
				if err != nil || q.Used() != used {
					t.Fatalf("k=%d kind=%d: %v", k, kind, err)
				}
				exp := 4 * m * ((k + 2047) / 2048)
				switch kind {
				case View8:
					alias := k%64 == 0 && uintptr(unsafe.Pointer(&a[0]))%4 == 0
					if (&a[0] == &q.raw[0]) != alias {
						t.Fatal("borrowing")
					}
					exp += m * ((k + 63) / 64) * 64
				case Blocks8:
					exp += used*64 + 31
					clear(a)
				case Blocks4:
					exp += used*32 + 28
					clear(a)
				}
				if q.Bytes() != exp || kind != View8 && q.Offset() != 0 {
					t.Fatal("space", kind, k, q.Bytes(), exp, q.Offset())
				}
				work := make([]uint32, q.WorkLen()+1)
				for i := range work {
					work[i] = 0xaaaaaaaa
				}
				dst := make([]int32, m+1)
				dst[m] = 123
				if q.Right(x, work) != nil || q.Mul(dst[:m], work) != nil || !slices.Equal(dst[:m], want) ||
					work[q.WorkLen()] != 0xaaaaaaaa || dst[m] != 123 {
					t.Fatal(kind, k, mis, dst, want)
				}
				if q.Right(x, work[2:]) != ErrShape || q.Right(x[1:], work) != ErrShape ||
					q.Mul(dst, work) != ErrShape || q.Mul(dst[:m], work[2:]) != ErrShape {
					t.Fatal("buffers")
				}
				if k == 2049 && testing.AllocsPerRun(4, func() { q.Right(x, work); q.Mul(dst[:m], work) }) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}

func TestBitmapEmpty(t *testing.T) {
	for _, kind := range []BitKind{View8, Blocks8, Blocks4} {
		src := make([]int8, 3*513)
		b, err := PackBitmap(src, 3, 513, kind)
		dst := []int32{-1, 2, 4}
		if err != nil || b.Used() != 0 || b.WorkLen() != 0 || b.Right(src[:513], nil) != nil ||
			b.Mul(dst, nil) != nil || !slices.Equal(dst, []int32{0, 0, 0}) || kind != View8 && b.Bytes() != 12 {
			t.Fatal(kind, err, b, dst)
		}
		if _, err := PackBitmap(src, 3, 512, kind); err != ErrShape {
			t.Fatal("shape")
		}
	}
	if _, err := PackBitmap([]int8{1}, 1, 1, 3); err != ErrShape {
		t.Fatal("kind")
	}
	var b *Bitmap
	if b.Right(nil, nil) != ErrShape || b.Mul(nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
