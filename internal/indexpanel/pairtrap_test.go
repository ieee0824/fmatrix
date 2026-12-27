//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe)

package indexpanel

import (
	"encoding/binary"
	"fmatrix/internal/coindex"
	"slices"
	"testing"
)

func TestMergedPlans(t *testing.T) {
	for n := 1; n <= 16; n++ {
		k := 8 * n
		for _, m := range []int{1, 256, 521} {
			a := make([]int8, m*k)
			for i := range m {
				for j := 0; j < n; j++ {
					if j%5 == 0 || m == 1 {
						continue
					}
					v := byte(i*7 + j)
					if j%2 == 0 {
						v %= 9
					}
					for b := range 8 {
						a[i*k+8*j+b] = int8(v >> b & 1)
					}
				}
			}
			original := slices.Clone(a)
			for mode := coindex.MergeGain; mode <= coindex.MergeGuard; mode++ {
				p, err := PackMerged(a, m, k, mode)
				if err != nil || !slices.Equal(original, a) {
					t.Fatal(mode, err)
				}
				verifyWide(t, p, a, 16)
				for j := range p.Groups() {
					mask := binary.LittleEndian.Uint16(p.data[stripHeader+4*j:])
					if n > 1 && m > 1 && mask&0x8421 != 0 {
						t.Fatal("kept zero-only source")
					}
				}
			}
		}
	}
	for _, f := range []struct {
		m, k int
		rule coindex.MergeRule
	}{{1, 16, 3}, {2, 8, 7}, {1, 15, 0}, {0, 16, 1}, {1, 136, 1}} {
		if _, err := PackMerged(make([]int8, f.k*f.m), f.m, f.k, f.rule); err != ErrShape {
			t.Fatal(f, err)
		}
	}
	if _, err := PackMerged([]int8{1, 0, 0, 0, 1, 2, 1, 0}, 1, 8, 0); err != ErrShape {
		t.Fatal("non-binary accepted")
	}
}
