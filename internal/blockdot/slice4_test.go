package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent finite search over every permitted dense start and length.
// For natural grouping both endpoints include a full four-byte group.
func TestSlice4Optimal(t *testing.T) {
	cases := 0
	for p := 1; p <= 16; p++ {
		n := (p + 7) &^ 7
		for mask := uint(0); mask < 1<<p; mask++ {
			records := bits.OnesCount(mask)
			for _, unit := range []int{1, 2} {
				e := extent{count: records}
				if mask != 0 {
					e.first = bits.TrailingZeros(mask) / unit * unit
					e.end = (bits.Len(mask) + unit - 1) / unit * unit
				}
				for _, space := range []bool{false, true} {
					score := func(bytes, loops int) int {
						if space {
							return bytes*10000 + loops
						}
						return loops*10000 + bytes
					}
					sparse := score(4*records, 38*(records/4)+11*(records%4))
					best := sparse
					for l := 8; l <= n; l += 8 {
						for j := 0; j+l <= n; j += unit {
							window := uint((1<<l)-1) << j
							if mask&^window == 0 {
								best = min(best, score(2*l, 54*(l/8)))
							}
						}
					}
					got := e.choose(n, space)
					value := sparse
					if got&denseFlag != 0 {
						lo := int((got &^ denseFlag) >> 16)
						l := int(uint16(got))
						if lo%unit != 0 || l%8 != 0 || lo+l > n || mask&^(uint((1<<l)-1)<<lo) != 0 {
							t.Fatal("illegal", p, mask, unit, got)
						}
						value = score(2*l, 54*(l/8))
					} else if int(got) != records {
						t.Fatal("count", p, mask)
					}
					if value != best {
						t.Fatal(p, mask, unit, space, value, best)
					}
					cases++
				}
			}
		}
	}
	if cases != 524280 {
		t.Fatal(cases)
	}
}

func TestSlice4Products(t *testing.T) {
	rng := rand.New(rand.NewPCG(25896, 1922))
	const m = 8
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 11, 15, 16, 17, 19, 31, 32, 33, 51, 77, 96, 101, 784, 8191, 8192, 8193, 8201, 16385, 32769, 131071} {
		b := make([]int8, 4*k+1)[1:]
		a := make([]int8, m*k+1)[1:]
		for j := range k {
			a[j] = -128
			a[k+j] = int8(rng.Uint32())
			if j%43 == 0 {
				a[2*k+j] = int8(rng.Uint32()) | 1
			}
			if j >= k-19 {
				a[3*k+j] = -74
			}
			if j >= 7 && j < k/2 {
				a[4*k+j] = 85
			}
			if j%4 == 2 || j%8 == 0 {
				a[5*k+j] = 127
			}
			for c := range 4 {
				b[4*j+c] = int8(rng.Uint32())
			}
			b[4*j] = -128
		}
		a[7*k-1] = -128
		want := oracle4(a, b, m, k)
		for _, refine := range []bool{false, true} {
			least := 0
			for _, space := range []bool{false, true} {
				p, err := PackSlice4(a, m, k, refine, space)
				if err != nil {
					t.Fatal(k, err)
				}
				if space && p.Bytes() > least {
					t.Fatal("wrong optimization", k, refine)
				}
				least = p.Bytes()
				w := p.WorkLen4()
				buf := make([]uint32, w+1)
				dst := make([]int32, 4*m+1)
				for i := range buf {
					buf[i] = 0xabcdef01
				}
				for i := range dst {
					dst[i] = 245
				}
				if p.Right4(b, buf) != nil || p.Mul4(dst[:4*m], buf) != nil || buf[w] != 0xabcdef01 || dst[m*4] != 245 || !slices.Equal(dst[:4*m], want) {
					t.Fatal(k, refine, space, dst, want)
				}
				if p.Right4(b[1:], buf) != ErrShape || p.Right4(b, buf[2:]) != ErrShape || p.Mul4(dst, buf) != ErrShape || p.Mul4(dst[:4*m], buf[2:]) != ErrShape {
					t.Fatal("shape")
				}
				if p.SparseRecords()+p.DensePairs() == 0 || k >= 96 && p.DenseSegments() == 0 {
					t.Fatal("coverage")
				}
				if k == 101 && testing.AllocsPerRun(10, func() { p.Right4(b, buf); p.Mul4(dst[:4*m], buf) }) != 0 {
					t.Fatal("heap")
				}
			}
		}
	}
}

func TestSlice4Holes(t *testing.T) {
	for _, refine := range []bool{false, true} {
		for _, k := range []int{3, 31, 500, 8192, 9007, 16385} {
			const m = 6
			src := make([]int8, m*k)
			b := make([]int8, 4*k)
			for j := range b {
				b[j] = int8(j*9 + 17)
			}
			for n := 0; n < min(30, k); n++ {
				if n != 0 {
					src[(n%m)*k+k-1-n] = int8(n)
					src[k-1-n] = -1
				}
				p, err := PackSlice4(src, m, k, refine, n%2 == 0)
				if err != nil || n == 0 && p.WorkLen4() != 0 {
					t.Fatal(err)
				}
				out := make([]int32, 4*m)
				out[3] = 111
				tmp := make([]uint32, p.WorkLen4())
				if p.Right4(b, tmp) != nil || p.Mul4(out, tmp) != nil || !slices.Equal(out, oracle4(src, b, m, k)) {
					t.Fatal(k, n, refine)
				}
			}
		}
	}
	if _, err := PackSlice4(nil, 0, 0, false, false); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackSlice4(make([]int8, 131072), 1, 131072, false, false); err != ErrShape {
		t.Fatal(err)
	}
	var a *Slice4
	if a.Right4(nil, nil) != ErrShape || a.Mul4(nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
