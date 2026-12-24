package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDot(t *testing.T) {
	r := rand.New(rand.NewPCG(24, 1224))
	for _, k := range []int{1, 2, 3, 7, 17, 63, 64, 65, 128, 190, 256, 311, 784, 1024, 4097, 131071} {
		const m = 6
		x := make([]int8, k)
		data := make([]int8, m*k)
		for j := range x {
			x[j] = int8(r.Uint32())
			if j < 128 || k > 4097 {
				x[j] = -128
			}
		}
		want := make([]int32, m)
		for i := range m {
			var sum int64
			for j := range k {
				v := int8(r.IntN(16) - 8)
				switch i {
				case 0:
					v = -128
				case 1:
					v = 127
				case 2:
					v = 0
				case 3:
					v -= 120
				case 4:
					v += 120
				case 5:
					if j/64%3 == 1 {
						v = int8(j/64 - 7)
					}
				}
				data[i*k+j] = v
				sum += int64(v) * int64(x[j])
			}
			if sum != int64(int32(sum)) {
				t.Fatal("overflow", sum)
			}
			want[i] = int32(sum)
		}
		for _, mode := range []Layout{Separate, Inline, Padded, Bytes} {
			a, err := Pack(data, m, k, mode, 4*r.IntN(8))
			if err != nil {
				t.Fatal(err)
			}
			right := make([]uint32, a.WorkLen()+1)
			for i := range right {
				right[i] = 0x69696969
			}
			if err = a.Right(x, right); err != nil || right[a.WorkLen()] != 0x69696969 {
				t.Fatal(err, "work guard")
			}
			for _, skip := range []bool{false, true} {
				if mode == Bytes && skip {
					continue
				}
				got := make([]int32, m+1)
				got[m] = 55
				if err = a.Mul(got[:m], right, skip); err != nil || got[m] != 55 || !slices.Equal(got[:m], want) {
					t.Fatal(k, mode, skip, got, want, err)
				}
				if k == 784 && testing.AllocsPerRun(10, func() {
					a.Right(x, right)
					a.Mul(got[:m], right, skip)
				}) != 0 {
					t.Fatal("product allocated")
				}
			}
		}
	}
}

func TestDotBuffers(t *testing.T) {
	a, _ := Pack([]int8{5}, 1, 1, Separate, 0)
	b, _ := Pack([]int8{5}, 1, 1, Bytes, 0)
	var empty *Matrix
	work := make([]uint32, a.WorkLen())
	dst := []int32{33}
	for _, err := range []error{
		a.Right([]int8{3, 4}, work), a.Right([]int8{3}, work[1:]),
		a.Mul(dst, work[1:], true), a.Mul(nil, work, false),
		b.Mul(dst, work, true), empty.Mul(nil, nil, false), empty.Right(nil, nil),
		new(Matrix).Mul(nil, nil, false), new(Matrix).Right(nil, nil),
	} {
		if err != ErrShape || dst[0] != 33 {
			t.Fatal(err, dst)
		}
	}
}
