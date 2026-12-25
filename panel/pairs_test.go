package panel

import (
	"slices"
	"sync"
	"testing"
)

// Each of eight rows votes only in its own widely spaced cells. A
// ninth, dense row has to follow the chosen order even though it has no
// votes. Force each granularity, both past 8192 and in the last cell.
func TestLocalPairs(t *testing.T) {
	const m = 9
	for _, k := range []int{128, 129, 130, 131, 8199, 16410} {
		for mode, tags := range []int{0, 1, (k + 15) / 16, (k + 3) / 4} {
			a := make([]int8, m*k)
			for i := range (k + 3) / 4 {
				pos := (i%8)*k + 4*i
				partner := 2
				switch mode {
				case 1:
					partner = 1
				case 2:
					partner = 1 + 2*((i/4)%2)
				case 3:
					partner = 1 + 2*(i%2)
				}
				a[pos] = -128
				if 4*i+partner < k {
					a[pos+partner] = 127
				}
			}
			for j := range k {
				a[8*k+j] = int8(j*7+13) | 1
			}
			own := slices.Clone(a)
			base, err := Prepare(a, m, k, LocalChain)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Prepare(a, m, k, LocalPairs)
			if err != nil || !slices.Equal(a, own) {
				t.Fatal(k, mode, err)
			}
			clear(a)
			x, y := base.Storage(), p.Storage()
			if y.OrderBytes != tags || y.Bytes > x.Bytes || y.Bytes != x.Bytes+tags-4*(x.Records-y.Records) ||
				x.DensePairs != y.DensePairs || x.ExtraRanges != y.ExtraRanges || base.TableLen() != p.TableLen() {
				t.Fatalf("k=%d mode=%d tags=%d chain=%+v pairs=%+v", k, mode, tags, x, y)
			}
			var wg sync.WaitGroup
			for _, n := range []int{1, 4, 7, 13} {
				wg.Go(func() {
					b := make([]int8, k*n+1)[1:]
					for j := range b {
						b[j] = int8(j*101 - 128)
					}
					right := slices.Clone(b)
					want := reference(own, b, m, k, n)
					dst := make([]int32, m*n+2)
					dst[0], dst[len(dst)-1] = 1729, 1732
					size, err := p.Sizes(n)
					if err != nil {
						t.Error(err)
						return
					}
					w := size.Make()
					guard := make([]uint32, size.Table+2)
					for i := range guard {
						guard[i] = 0x1234abcd
					}
					w.Table = guard[1 : 1+size.Table]
					if err := p.Mul(dst[1:m*n+1], b, n, w); err != nil || !slices.Equal(dst[1:m*n+1], want) || !slices.Equal(right, b) ||
						dst[0] != 1729 || dst[len(dst)-1] != 1732 || guard[0] != 0x1234abcd || guard[len(guard)-1] != 0x1234abcd {
						t.Error("boundary or product", k, n, mode, err)
					}
				})
			}
			wg.Wait()
			if k == 128 {
				w := make([]uint32, p.TableLen())
				dst := make([]int32, m*4)
				b := make([]int8, k*4)
				if testing.AllocsPerRun(10, func() {
					if p.Mul4(dst, b, w) != nil {
						panic("Mul4")
					}
				}) != 0 {
					t.Fatal("allocation in Mul4", mode)
				}
			}
		}
	}
}
