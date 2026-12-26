//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

// Make every table entry necessary at least once. Also include all
// locations of two opposite-phase length-57 gaps, with all rotations.
func circleBoundary() []byte {
	var cols []byte
	put := func(x int, gaps [16]int) {
		var row [16]byte
		for i, d := range gaps {
			row[i] = byte(x & 127)
			x += d
		}
		slices.Sort(row[:])
		cols = append(cols, row[:]...)
	}
	for x := range 128 {
		gaps := [16]int{}
		for i := range gaps {
			gaps[i] = 1
		}
		for d := 1; d <= 56; d++ {
			gaps[0], gaps[1], gaps[2] = d, 58, 57-d
			put(x, gaps)
		}
		gaps[0], gaps[1], gaps[2] = 57, 1, 1
		for i := 1; i < 16; i += 2 {
			gaps[i] = 57
			put(x, gaps)
			gaps[i] = 1
		}
	}
	return cols
}

func TestCircleCode(t *testing.T) {
	cols := append(circleBoundary(), quotaColumns(16384)...)
	m := len(cols) / 16
	p, err := PackCircle(cols, m, 128, 16, false)
	if err != nil {
		t.Fatal(err)
	}
	q, err := PackCircle(cols, m, 128, 16, true)
	if err != nil {
		t.Fatal(err)
	}
	var used [circleEntries]bool
	for i := range m {
		row := cols[i*16 : i*16+16]
		a, b := p.words[3*i:3*i+3], q.words[3*i:3*i+3]
		if !slices.Equal(a, b) {
			t.Fatalf("row %v scalar=%v native=%v", row, adjacentIDs(a), adjacentIDs(b))
		}
		var got [16]byte
		sum := 0
		for j, num := range adjacentIDs(b) {
			if num >= circleEntries || j == 0 && num >= 1024 || j >= 2 && num >= 29*128 {
				t.Fatal(row, j, num)
			}
			if i < 8192 {
				used[num] = true
			}
			x, d := int(num%128), int(num/128)+1
			if d == 57 {
				x *= 2
			}
			sum += d
			got[2*j], got[2*j+1] = byte(x), byte((x+d)%128)
		}
		// A sum <= 64 and exact endpoints alone would permit crossing
		// arcs. Check that one of the two cyclic orders was followed.
		for j := 0; j < 16; j += 2 {
			at, found := slices.BinarySearch(row, got[j])
			if !found || row[(at+1)&15] != got[j+1] {
				t.Fatal("not consecutive", row, got)
			}
		}
		slices.Sort(got[:])
		if !slices.Equal(got[:], row) || sum > 64 {
			t.Fatal(row, got, sum)
		}
	}
	for id, ok := range used {
		if !ok {
			t.Fatal("unattained edge", id)
		}
	}
}

func TestCircleProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 7, 64, 129, 4096, 8192} {
		cols := quotaColumns(m)
		if m == 8192 {
			cols = circleBoundary()
		}
		raw := slices.Clone(cols)
		p, err := PackCircle(raw, m, 128, 16, true)
		if err != nil || p.Bytes() != 12*m || p.WorkLen4() != 14464 {
			t.Fatal(err)
		}
		clear(raw)
		for j := range 3 {
			checkNarrowProduct(t, m, cols, p.Schedule(j))
		}
	}
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8(23*i + i/7)
	}
	a, w := make([]uint32, 14464), make([]uint32, 14464)
	fillCircle(a, b, false)
	fillCircle(w, b, quotaNative(b, w))
	for i := range a {
		if a[i] != w[i] {
			t.Fatal("table entry", i/2, a[i], w[i])
		}
	}
}

func TestCircleInvalid(t *testing.T) {
	for _, vec := range []bool{false, true} {
		c := quotaColumns(65)
		for _, start := range []int{0, 32 * 16, 64 * 16} {
			for j := range 16 {
				i := start + j
				old := c[i]
				for _, bad := range []byte{128, 255, c[start+((j+1)&15)]} {
					c[i] = bad
					if _, err := PackCircle(c, 65, 128, 16, vec); err != ErrShape {
						t.Fatal(vec, start, j, bad, err)
					}
				}
				c[i] = old
			}
		}
	}
}
