//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestCircleTenProfiles(t *testing.T) {
	checkCircleProfiles(t, circleTenRows)
}

// Artificial low digits isolate the decoder even for combinations of
// tag bits and profiles which cannot occur in a real 16-column row.
// The synthetic work area spans all 13-bit indices.
func checkCircleProfiles(t *testing.T, kernel func(*int32, *uint64, *uint16, *uint32, *uint32, int)) {
	t.Helper()
	p := &CircleTen{}
	keys := p.profiles()
	var high [8]uint32
	var expected [][8]uint32
	seen := 0
	var visit func(int, int)
	visit = func(i, budget int) {
		if i < 8 {
			first := 0
			if i > 0 {
				first = int(high[i-1])
			}
			for q := first; q <= budget; q++ {
				high[i] = uint32(q)
				visit(i+1, budget-q)
			}
			return
		}
		if profileKey(high) != keys[seen] {
			t.Fatal("profile order", high, seen)
		}
		for mask := 0; mask < 256; mask++ {
			var a [8]uint32
			for j, q := range high {
				a[j] = q<<9 | uint32(mask>>j&1)<<8 | uint32((mask+29*j)&255)
			}
			u, tag := circleTenCode(&keys, a)
			if int(tag>>7) != seen {
				t.Fatal(high, tag)
			}
			p.low = append(p.low, u)
			p.tag = append(p.tag, tag)
			got := p.ids(len(p.low) - 1)
			slices.Sort(a[:])
			slices.Sort(got[:])
			if got != a {
				t.Fatal(high, mask, got, a)
			}
			expected = append(expected, a)
		}
		seen++
	}
	visit(0, 14)
	if seen != 463 || len(expected) != 463*256 {
		t.Fatal(seen)
	}
	table := make([]uint32, 2*8192)
	if !quotaNative(make([]int8, 512), table) {
		return
	}
	out := make([]int32, 4*len(expected))
	for j := range table {
		table[j] = uint32(j) * 0x9e3779b9 & 0x0fff0fff
	}
	kernel(&out[0], &p.low[0], &p.tag[0], &p.high[0], &table[0], len(p.low))
	for i, a := range expected {
		for lane := range 4 {
			want := int32(0)
			for _, id := range a {
				want += int32(int16(table[int(id)*2+lane/2] >> (16 * (lane % 2))))
			}
			if out[4*i+lane] != want {
				t.Fatal(i, lane, a, out[4*i+lane], want)
			}
		}
	}
}

func TestCircleTenProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 7, 16, 129, 4096, 8192} {
		cols := quotaColumns(m)
		if m == 8192 {
			cols = circleBoundary()
		}
		raw := slices.Clone(cols)
		p, err := PackCircleTen(raw, m, 128, 16)
		if err != nil || p.Bytes() != 10*m+1852 || p.WorkLen4() != 14464 {
			t.Fatal(err)
		}
		q, err := PackCircle(raw, m, 128, 16, true)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		for i := range m {
			got, want := p.ids(i), adjacentIDs(q.words[3*i:])
			slices.Sort(got[:])
			slices.Sort(want[:])
			if got != want {
				t.Fatal(i, got, want)
			}
		}
		checkNarrowProduct(t, m, cols, p)
	}
	x := quotaColumns(3)
	x[31] = x[30]
	if _, err := PackCircleTen(x, 3, 128, 16); err != ErrShape {
		t.Fatal(err)
	}
}
