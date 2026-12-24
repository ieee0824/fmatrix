package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPackTwo4(t *testing.T) {
	r := rand.New(rand.NewPCG(123, 8012))
	const m = 8
	for _, k := range []int{1, 2, 3, 15, 16, 17, 49, 133, 777, 8191, 8192, 8193, 8207, 8209, 16651, 131071} {
		a, b := make([]int8, m*k+1)[1:], make([]int8, 4*k+3)[3:]
		for i := range m {
			for j := range k {
				at := j % 8192
				switch i {
				case 0:
					a[i*k+j] = -128
				case 1, 2, 3, 4:
					if at < 16 || at >= 8192-16 || k-j <= 16 || i >= 2 && at == 500 || i >= 3 && at == 600 || i >= 4 && at == 700 {
						a[i*k+j] = int8(r.Uint32()) | 1
					}
				case 5:
					if (at >= 31 && at < 156 || at >= 301 && at < 661) && r.IntN(10) > 1 || j == 0 || j == 239 || j+1 == k {
						a[i*k+j] = 67
					}
				case 6:
					if r.IntN(3) == 0 {
						a[i*k+j] = -23
					}
				}
			}
		}
		for j := range b {
			b[j] = int8(r.Uint32())
		}
		want := oracle4(a, b, m, k)
		for _, refine := range []bool{false, true} {
			for _, space := range []bool{false, true} {
				p, err := PackTwo4(a, m, k, refine, space)
				if err != nil {
					t.Fatal(err)
				}
				q, err := PackPatch4(a, m, k, refine, space)
				if err != nil || p.WorkLen4() != q.WorkLen4() || space && p.Bytes() > q.Bytes() {
					t.Fatal(k, refine, space, err)
				}
				if !refine && k == 8192 {
					if p.desc[1] != 0x80000007 || p.desc[2] != 0xc0000007 || p.SecondSegments() < 4 || p.MixedSegments() < 3 ||
						!slices.Equal(p.outside[:7], []uint32{0xff000008, 1, 0xff000008, 2, 0xff000008, 3, 0xff000008}) {
						t.Fatalf("%x %x", p.desc, p.outside)
					}
				}
				buf := make([]uint32, p.WorkLen4()+1)
				dst := make([]int32, 4*m+1)
				buf[len(buf)-1] = 43
				dst[4*m] = -1
				if p.Right4(b, buf) != nil || p.Mul4(dst[:4*m], buf) != nil || !slices.Equal(dst[:4*m], want) || dst[4*m] != -1 || buf[len(buf)-1] != 43 {
					t.Fatal(k, refine, space, dst, want)
				}
			}
		}
	}
	if _, err := PackTwo4(nil, -1, 1, true, false); err != ErrShape {
		t.Fatal(err)
	}
}

func TestSlotMask(t *testing.T) {
	rng := rand.New(rand.NewPCG(106, 138))
	for off := range 4 {
		for k := 1; k <= 257; k++ {
			row := make([]int8, k+off+32)
			a := row[off : off+k]
			for j := range row {
				row[j] = 55
			}
			for j := range a {
				if rng.IntN(5) < 3 {
					a[j] = 0
				} else {
					a[j] = int8(rng.Uint32())
				}
			}
			var got slotMask
			for j := range got {
				got[j] = 0xaaaaaaaa
			}
			width, step := got.fill(a, nil)
			if step != 2 || width != naturalSlots(k) {
				t.Fatal(step, width)
			}
			for j := range 32 * ((width + 31) / 32) {
				v := 2*(j&^1) + (j & 1)
				nonempty := v < k && a[v] != 0 || v+2 < k && a[v+2] != 0
				if (got[j/32]>>uint(j&31)&1 != 0) != nonempty {
					t.Fatal(off, k, j)
				}
			}
			if got[(width+31)/32] != 0xaaaaaaaa {
				t.Fatal("overrun")
			}
		}
	}
}
