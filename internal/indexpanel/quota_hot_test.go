//go:build !armprobe || hotprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func TestLowPairs(t *testing.T) {
	for m := uint32(0); m < 1<<15; m++ {
		var want, high uint32
		for i := 0; i < 15; i++ {
			if m>>i&1 != 0 {
				want |= 1 << i
				i++
			}
		}
		for i := 14; i >= 0; i-- {
			if m>>i&1 != 0 {
				high |= 1 << i
				i--
			}
		}
		if lowPairs(m) != want || bits.Reverse32(lowPairs(bits.Reverse32(m))) != high {
			t.Fatal(m)
		}
	}
}

// All choices with equal half counts share the same adjacency masks.
func occupancies(t *testing.T, check func(*[16]byte, int)) {
	var row [16]byte
	total := 0
	var visit func(int, int, int, int)
	visit = func(half, start, pos, want int) {
		if half == 10 {
			if pos != 16 {
				return
			}
			total++
			check(&row, want)
			return
		}
		width := 13
		if half == 7 || half == 9 {
			width = 12
		}
		for n := 0; n <= min(width, 16-pos); n++ {
			if n > 0 {
				row[pos+n-1] = byte(start + n - 1)
			}
			visit(half+1, start+width, pos+n, want+n/2)
		}
	}
	visit(0, 0, 0, 0)
	// C(25,9) minus the disjoint cases of eight widths 13 and two 12.
	if total != 2042975-8*55-2*220 {
		t.Fatal(total)
	}
}

func TestLocalOccupancies(t *testing.T) {
	var h localRanks
	h.init()
	occupancies(t, func(row *[16]byte, want int) {
		near, wide := localEdges(h.masks(row))
		all := near | wide
		if bits.OnesCount32(near) != want || all&(all<<1) != 0 || bits.OnesCount32(all) < 6 || all>>15 != 0 {
			t.Fatal(row, near, wide, want)
		}
	})
}

func TestLocalQuota(t *testing.T) {
	const m = 12289
	cols := quotaColumns(m)
	p, err := PackQuotaLocal(cols, m, 128, 16)
	if err != nil || p.Bytes() != 12*m || p.WorkLen4() != 3150 {
		t.Fatal(err)
	}
	var h localRanks
	h.init()
	for i := range m {
		row := (*[16]byte)(cols[i*16 : i*16+16])
		var count [10]int
		for _, x := range row {
			count[h.label[x]]++
		}
		want := 0
		for _, n := range count {
			want += n / 2
		}
		near, cross := localEdges(h.masks(row))
		all := near | cross
		if all&(all<<1) != 0 || all>>15 != 0 || bits.OnesCount32(all) < 6 || bits.OnesCount32(near) != want {
			t.Fatal("invalid adjacency", i, count, near, cross, want)
		}
		short := 0
		for _, word := range p.words[i*3 : i*3+2] {
			for _, j := range [3]uint32{word & 1023, word >> 10 & 2047, word >> 21} {
				if j < 756 {
					short++
				}
				if j >= 1575 {
					t.Fatal("rank", j)
				}
			}
		}
		if short != min(6, want) {
			t.Fatal("prefix", i, short, want)
		}
	}
	b, w := make([]int8, 512), make([]uint32, p.WorkLen4())
	dst, want := make([]int32, m*4), make([]int32, m*4)
	// Rebuild every column by using four unit vectors at a time.
	for t0 := range 32 {
		clear(b)
		clear(want)
		for j := range 4 {
			b[16*t0+j*5] = 1
		}
		for i, col := range cols {
			if int(col)/4 == t0 {
				want[4*(i/16)+int(col)%4]++
			}
		}
		if err := p.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
			t.Fatal(t0, err)
		}
	}
	if _, err = PackQuotaLocal(cols, m, 127, 16); err != ErrShape {
		t.Fatal("shape")
	}
	cols[0] = cols[1]
	if _, err = PackQuotaLocal(cols, m, 128, 16); err != ErrShape {
		t.Fatal("order")
	}
}
