//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

// All 56 distances, including descriptors whose second input wraps.
// This synthetic stream deliberately has many more sums than one plan.
func shapeStream() *Shapes {
	p := &Shapes{counts: make([]uint16, 24)}
	for region := range 3 {
		for s := range 8 {
			width := bits.Len(uint(1 | 2*s))
			for d := 1; d <= 56; d++ {
				if shapeRegion(d, 3) != 8*region {
					continue
				}
				for x := 0; x+width <= 128; x++ {
					p.counts[region*8+s]++
					p.starts = append(p.starts, uint16(x|((x+d)%128)<<8))
					p.slots += 1 + bits.OnesCount(uint(s))
				}
			}
		}
	}
	return p
}

func TestShapeStreams(t *testing.T) {
	f := shapeStream()
	if len(f.starts) != 56392 {
		t.Fatal("descriptor coverage", len(f.starts))
	}
	for i := range 6 {
		f.last = i&1 != 0
		b := make([]int8, 512)
		for j := range b {
			b[j] = []int8{-128, 127, int8(j*31 + j/11)}[i/2]
		}
		n := f.WorkLen4()
		out, want := make([]uint32, n+2), make([]uint32, n)
		out[0], out[n+1] = 19, 23
		f.fill(out[1:n+1], b, quotaNative(b, out[1:]))
		f.fill(want, b, false)
		if out[0] != 19 || out[n+1] != 23 || !slices.Equal(out[1:n+1], want) {
			t.Fatal("shape stream", i)
		}
	}
}

func TestShapes(t *testing.T) {
	full := circleBoundary()
	cases := [][]byte{quotaColumns(1), quotaColumns(257), quotaColumns(2048), quotaColumns(8192), full, allQuartetColumns(t)}
	for i := range 16 {
		cases = append(cases, full[(64*i+56)*16:(64*i+57)*16])
	}
	seen := 0
	for _, c := range cases {
		m := len(c) / 16
		f, err := PackShapes(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		fixed, err := PackIntervals(c, m, 128, 16, FreeFour)
		if err != nil {
			t.Fatal(err)
		}
		short, err := PackIntervals(c, m, 128, 16, FewestSlots)
		if err != nil {
			t.Fatal(err)
		}
		a := fixed.(*Fragments)
		if len(f.starts) != len(a.starts) || f.last != a.last || f.WorkLen4()+6 != short.WorkLen4() {
			t.Fatal("failed to meet both bounds", m)
		}
		regions := 1
		if f.slots > 2048 {
			regions++
		}
		if f.slots > 4096 {
			regions++
		}
		seen |= 1 << regions
		if len(f.counts) != 8*regions || f.Bytes() != a.Bytes()+16*regions {
			t.Fatal("representation", m)
		}
		// Reconstruct the pairs and compare each row in the original
		// order, so aliasing ranks cannot hide behind a coincidental sum.
		p, err := PackBands(c, m, 128, 16, BandRadius)
		if err != nil {
			t.Fatal(err)
		}
		var table []int
		i := 0
		for bin, n := range f.counts {
			for range n {
				x, y := int(f.starts[i]&255), int(f.starts[i]>>8)
				d := (y - x + 128) % 128
				if d == 0 || d > 56 || shapeRegion(d, regions) != bin&^7 {
					t.Fatal("misplaced descriptor")
				}
				for off := range 4 {
					if (1|2*(bin&7))>>off&1 != 0 {
						if x+off >= 128 {
							t.Fatal("crossing")
						}
						table = append(table, d*128+x+off)
					}
				}
				i++
			}
		}
		if f.last {
			for x := 0; x < 128; x += 2 {
				table = append(table, 57*128+x)
			}
		}
		if i != len(f.starts) || 2*len(table) != f.WorkLen4() {
			t.Fatal("missing entry")
		}
		for j := 0; j < len(p.words); j += 3 {
			ranks := adjacentIDs(f.words[j:])
			for k, id := range adjacentIDs(p.words[j:]) {
				d, x := int(p.ds[id>>7]), int(id&127)
				if d == 57 {
					x *= 2
				}
				if table[ranks[k]] != d*128+x {
					t.Fatal("changed pair", j, k)
				}
			}
		}
		checkNarrowProduct(t, m, c, f)
	}
	if seen != 14 {
		t.Fatal("untested field boundary", seen)
	}
	bad := quotaColumns(1)
	bad[1] = bad[0]
	if _, err := PackShapes(bad, 1, 128, 16); err != ErrShape {
		t.Fatal("duplicate")
	}
}
