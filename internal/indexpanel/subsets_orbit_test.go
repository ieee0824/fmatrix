//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Check every slot, including ones not referenced by any input row.
// The union and cardinality oracle is the older transfer encoder.
func TestSubsetOrbitPrograms(t *testing.T) {
	rng := rand.New(rand.NewPCG(771, 981))
	for _, n := range []int{32, 36, 40} {
		l := transferPattern(n)
		image := rng.Perm(256)[:n]
		order := make([]byte, n)
		for i, v := range image {
			order[i] = byte(v)
		}
		last := 0
		for j, id := range orbitIDs(n) {
			u := &orbitPrograms[id]
			var part subsetPart
			_ = l.build(j, &part, order, new([256]uint64))
			if u.cols != len(part.cols) || u.entries != len(part.recipes) || u.entries < last {
				t.Fatal(n, j, "shape")
			}
			last = u.entries
			recipes := make([]uint16, u.entries)
			u.enumerate(func(at, mask int) { recipes[at] = halfRecipe(mask, u.cols) })
			slices.Sort(recipes)
			slices.Sort(part.recipes)
			if !slices.Equal(part.recipes, recipes) {
				t.Fatal(n, j, "coverage")
			}
			bias := 0
			if j == 0 {
				bias = 16
			}
			b := make([]int8, 1025)[1:]
			got := make([]uint32, u.entries*2+2)
			want := make([]uint32, u.entries*2)
			for k := range 19 {
				for i := range b {
					switch k {
					case 0:
						b[i] = -128
					case 1:
						b[i] = 127
					case 2:
						b[i] = int8(-128 + 255*((i/4+i)%2))
					default:
						b[i] = int8(rng.Uint32())
					}
				}
				u.scalar(want, b, part.cols, order[l.pivot], bias)
				if !orbitNative(id, got[1:], b, part.cols, order[l.pivot], bias) {
					continue
				}
				if got[0] != 0 || got[len(got)-1] != 0 {
					t.Fatal(n, j, "bounds")
				}
				for i, x := range want {
					if got[i+1] != x {
						t.Fatalf("n=%d part=%d pass=%d slot=%d word=%d got=%08x want=%08x", n, j, k, i/2, i%2, got[1+i], x)
					}
				}
			}
		}
	}
}

func TestSubsetOrbitPlans(t *testing.T) {
	for _, n := range []int{32, 36, 40} {
		for _, dirty := range []bool{false, true} {
			const m = 4099
			cols := templateColumns(m, n, false, dirty)
			p, ok := TryTransferSubsets(cols, m, 256, TransferOptions{MaxRewrites: m / 4})
			if !ok {
				t.Fatal(n)
			}
			half, ok := TryOrbitSubsets(cols, m, 256, m/4, true)
			if !ok || half.Bytes() != p.Bytes() || half.WorkLen4() != p.WorkLen4() {
				t.Fatal(n, "half")
			}
			direct, ok := TryOrbitSubsets(cols, m, 256, m/4, false)
			if !ok {
				t.Fatal(n, "decline")
			}
			x := direct.(*OrbitTables)
			y := half.(*SubsetTables)
			if !slices.Equal(x.base.data, y.data) || !slices.Equal(x.base.rows, p.rows) || !slices.Equal(x.base.raw, p.raw) {
				t.Fatal("relabeling", n)
			}
			size := 0
			for _, u := range p.Entries() {
				size += u
			}
			if x.WorkLen4() != 2*size || x.Bytes() != p.Bytes()-2*size+1 {
				t.Fatal(n, "payload")
			}
			checkSubsetProduct(t, x, cols, 256, 16)
			checkSubsetProduct(t, y, cols, 256, 16)
			if len(p.rows) > 0 {
				if _, ok := TryOrbitSubsets(cols, m, 256, len(p.rows)-1, false); ok {
					t.Fatal("over budget")
				}
			}
		}
	}
	if _, ok := TryOrbitSubsets(nil, 64, 128, 0, false); ok {
		t.Fatal("invalid")
	}
}
