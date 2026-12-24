package worddot

import (
	"slices"
	"testing"
)

func TestShortRecipes(t *testing.T) {
	for _, w := range []int{1, 2} {
		for _, mini := range []bool{false, true} {
			codes := shortCodes(w, mini)
			for index := 0; index < 1<<(4*w); index++ {
				var row [4]int8
				for j := range row {
					v := (index >> (j * w)) & ((1 << w) - 1)
					if v >= 1<<(w-1) {
						v -= 1 << w
					}
					row[j] = int8(v)
				}
				if int(shortIndex(quad(row[:]), w)) != index {
					t.Fatal(index, row)
				}
				if index > 0 && codes[index] == 0 {
					t.Fatal("empty code", index)
				}
				masks, err := PackMasks(row[:], 1, 4, w, 4, mini)
				if err != nil {
					t.Fatal(err)
				}
				ref := *masks
				ref.items = make([]uint16, len(masks.items))
				ref.cuts = make([]uint32, len(masks.cuts))
				ref.ends = make([]int32, len(masks.ends))
				n, c, err := ref.scan(row[:], nil, mini, true)
				if err != nil || n != len(masks.items) || c != len(masks.cuts) ||
					!slices.Equal(ref.items, masks.items) || !slices.Equal(ref.cuts, masks.cuts) || !slices.Equal(ref.ends, masks.ends) {
					t.Fatal(w, index, mini)
				}
			}
		}
	}
}

func TestInvalidPackedMasks(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		for _, g := range []int{4, 8} {
			for i := range 2 * g {
				for _, v := range []int8{-128, 127, int8(1 << (w - 1)), -int8(1<<(w-1)) - 1} {
					row := make([]int8, 2*g)
					row[i] = v
					if _, err := PackMasks(row, 1, len(row), w, g, true); err != ErrValue {
						t.Fatal(w, g, i, v, err)
					}
				}
			}
		}
	}
}
