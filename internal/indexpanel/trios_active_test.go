//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestActiveTrios(t *testing.T) {
	r := rand.New(rand.NewPCG(20261228, 21))
	for n := 1; n <= 16; n++ {
		k := 8 * n
		for _, active := range []uint16{0, 1, 1 << (n - 1), 0x8554, 0x968b, 0xffff} {
			active &= uint16(1<<n - 1)
			m := 259
			a := make([]int8, m*k)
			for g := range n {
				if active>>g&1 == 0 {
					continue
				}
				for i := range m {
					x := r.IntN(256)
					switch g % 4 {
					case 0:
						x = 255 // one constant nonempty code
					case 1:
						x = i % 7
					case 2:
						x = 0 // only the last row proves it is live
					}
					for bit := range 8 {
						a[i*k+g*8+bit] = int8(x >> bit & 1)
					}
				}
				a[(m-1)*k+g*8+7] = 1
			}
			original := slices.Clone(a)
			for limit := 1; limit <= 3; limit++ {
				p, err := PackActiveTrios(a, m, k, limit)
				if err != nil || p.m != m || p.k != k || !slices.Equal(a, original) {
					t.Fatal(n, active, limit, err)
				}
				seen := uint16(0)
				for j := range p.Groups() {
					c := binary.LittleEndian.Uint16(p.data[stripHeader+4*j:])
					width := int(c >> 12)
					if width < 1 || width > limit {
						t.Fatal("group limit")
					}
					for i := range width {
						bit := uint16(1) << ((c >> (4 * i)) & 15)
						if seen&bit != 0 {
							t.Fatal("duplicate")
						}
						seen |= bit
					}
				}
				if seen != max(active, 1) || p.Groups()*limit < bits.OnesCount16(seen) {
					t.Fatal("cover", seen, active)
				}
				if bits.OnesCount16(active) == n {
					control, err := PackTrios(a, m, k, []TrioMode{TrioSolo, TrioPairOps, TrioOps}[limit-1])
					if err != nil || !slices.Equal(p.data, control.data) {
						t.Fatal("changed full cover")
					}
				}
				checkTrio(t, p, a)
			}
		}
	}
}

func TestInvalidActiveTrios(t *testing.T) {
	for _, v := range [][3]int{{0, 8, 2}, {1, 0, 1}, {1, 7, 1}, {1, 136, 1}, {1, 8, 0}, {1, 8, 4}, {2, 8, 1}} {
		if _, err := PackActiveTrios(make([]int8, 8), v[0], v[1], v[2]); err != ErrShape {
			t.Fatal("shape", v)
		}
	}
	if _, err := PackActiveTrios([]int8{0, 0, 0, 0, -1, 0, 0, 0}, 1, 8, 3); err != ErrShape {
		t.Fatal("alphabet")
	}
}
