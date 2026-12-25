//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Exhaust all masks and, for each 16-set, all its unordered splits
// into two 8-sets. Either part may be noncontiguous. The long budget
// is one for the entire set, not one per ordinary group.
func TestSpacingInlineSubsets(t *testing.T) {
	for _, u := range [][18]uint32{
		{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 256, 257, 262, 263, 1031},
		{0, 8, 16, 24, 400, 408, 416, 424, 432, 440, 448, 456, 800, 808, 816, 824, 1030, 1031},
		{2064, 2098, 2101, 2208, 2215, 2304, 2326, 3048, 3056, 3064, 3072, 3080, 3088, 3096, 3104, 3112, 3900, 4095},
	} {
		free, one := make([]byte, 1<<len(u)), make([]byte, 1<<len(u))
		for mask := 1; mask < len(free); mask++ {
			n := bits.OnesCount(uint(mask))
			switch n {
			case 8:
				span := u[bits.Len(uint(mask))-1] - u[bits.TrailingZeros(uint(mask))]
				if span <= 262 {
					free[mask] = 1
				}
				if span <= 1030 {
					one[mask] = 1
				}
			case 16:
				rem := mask & (mask - 1)
				for sub := rem; sub != 0; sub = (sub - 1) & rem {
					if bits.OnesCount(uint(sub)) != 8 {
						continue
					}
					other := mask ^ sub
					free[mask] = max(free[mask], free[sub]+free[other])
					one[mask] = max(one[mask], one[sub]+free[other], free[sub]+one[other])
				}
			}
			var x [18]uint32
			at := 0
			for z := mask; z != 0; z &= z - 1 {
				j := bits.TrailingZeros(uint(z))
				x[at] = u[j]<<20 | uint32(j*291+3)
				at++
				sub := mask ^ (1 << j)
				free[mask] = max(free[mask], free[sub])
				one[mask] = max(one[mask], one[sub])
			}
			r, a := chooseInlineSpacing(x[:n], true)
			total := r
			if a >= 0 {
				total++
			}
			if r != int(free[mask]) || total != int(one[mask]) {
				t.Fatal(u, mask, r, a, total, free[mask], one[mask])
			}
			if n >= 8 {
				checkInlineWords(t, x[:n], r, a)
			}
		}
	}
}

// Independent weighted interval DP. For each possible long window,
// maximize first the ordinary count and then the number of unused
// slots in the window. An ordinary group can skip its interior slots.
// This uses the ordinary uncrossing lemma but neither greedy walk nor
// an assumption that the long group lies between ordinary groups.
func inlineSpacingDP(x []uint32) (int, int) {
	n := len(x)
	unit := n + 1
	prefix, best := make([]int, n+1), make([]int, n+1)
	score := 0
	for _, v := range x {
		a := v >> 20
		for j, q := range x {
			u := q >> 20
			prefix[j+1] = prefix[j]
			if a <= u && u <= a+1030 {
				prefix[j+1]++
			}
			best[j+1] = best[j] + prefix[j+1] - prefix[j]
			for i := j - 7; i >= 0 && u-(x[i]>>20) <= 262; i-- {
				free := min(j-i-7, prefix[j]-prefix[i+1])
				best[j+1] = max(best[j+1], best[i]+unit+free)
			}
		}
		score = max(score, best[n])
	}
	g := score / unit
	if score%unit >= 8 {
		return g, g + 1
	}
	return g, g
}

func checkInlineWords(t *testing.T, x []uint32, g, a int) {
	size := len(x) - len(x)/8 - g
	if a >= 0 {
		size--
	}
	out := make([]uint32, size+1)
	out[size] = 0xacceded2
	tag := inlineSpacingPayload(out[:size], x, g, a)
	reg, left, long := inlineSpacingCounts(tag)
	if out[size] != 0xacceded2 || int(reg) != g || (a >= 0) != long || int(left)+8*g+8*boolSpacing(long) != len(x) || tag&(denseFlag|mixedFlag) != 0 {
		t.Fatal("descriptor", x, tag, g, a)
	}
	z := out[:size]
	got := make([]uint32, 0, len(x))
	for i := 0; i < g+boolSpacing(long); i++ {
		slots := inlineSpacingRegular(z)
		if i == g {
			slots = inlineSpacingLong(z, tag)
		}
		if slots[7]-slots[0] > 1030 || i < g && slots[7]-slots[0] > 262 || !slices.IsSorted(slots[:]) {
			t.Fatal("span", x, slots, i)
		}
		for j, u := range slots {
			w := z[1+j/2] >> uint((j&1)*8)
			got = append(got, u<<20|w&255|w>>8&0xff00)
		}
		z = z[6:]
	}
	for range left / 8 {
		for j, u := range spacingAbsolute(z) {
			got = append(got, u<<20|(z[j/2]>>uint(16*(j&1)))&65535)
		}
		z = z[7:]
	}
	got = append(got, z...)
	slices.Sort(got)
	if !slices.Equal(x, got) {
		t.Fatal("inline round trip", g, a, x, got, tag)
	}
}

func boolSpacing(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestSpacingInlineDP(t *testing.T) {
	rng := rand.New(rand.NewPCG(262, 1030))
	for test := range 4096 {
		n := rng.IntN(64) + 1
		x := make([]uint32, n)
		for i := range x {
			// Combine tight clusters with both boundary distances.
			width := []int{300, 1024, 1300, 2048, 4096}[test%5]
			u := rng.IntN(width)
			if test%3 == 0 {
				u = (u/400)*400 + rng.IntN(90)
			}
			x[i] = uint32(u) << 20
		}
		slices.Sort(x)
		x = slices.Compact(x)
		for i := range x {
			x[i] |= rng.Uint32() & 65535
		}
		g, total := inlineSpacingDP(x)
		r, a := chooseInlineSpacing(x, true)
		if g != r || total != r+boolSpacing(a >= 0) {
			t.Fatal(test, x, r, a, g, total)
		}
		checkInlineWords(t, x, r, a)
	}
}

func TestSpacingInlineCrossings(t *testing.T) {
	for _, v := range []struct {
		slots          []int
		regular, total int
	}{
		// The long group must surround all eight ordinary slots.
		{[]int{0, 8, 16, 24, 400, 408, 416, 424, 432, 440, 448, 456, 800, 808, 816, 824}, 1, 2},
		// Forward alone and reverse alone both leave a span of 1080.
		// Using the two ends together leaves a span of 1016.
		{[]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 450, 458, 466, 474, 482, 490, 1080, 1088, 1096, 1104, 1112, 1120, 1128, 1136, 1144}, 2, 3},
		{[]int{0, 8, 16, 24, 32, 40, 48, 262}, 1, 1},
		{[]int{0, 8, 16, 24, 32, 40, 48, 263}, 0, 1},
		{[]int{0, 8, 16, 24, 32, 40, 48, 1030}, 0, 1},
		{[]int{0, 8, 16, 24, 32, 40, 48, 1031}, 0, 0},
		// Two long octets would fit individually. Only one is allowed.
		{[]int{0, 64, 128, 192, 256, 320, 384, 448, 1600, 1664, 1728, 1792, 1856, 1920, 1984, 2048}, 0, 1},
	} {
		x := make([]uint32, len(v.slots))
		for i, u := range v.slots {
			x[i] = uint32(u)<<20 | uint32(i*7919+12)&65535
		}
		g, total := inlineSpacingDP(x)
		r, a := chooseInlineSpacing(x, true)
		if g != v.regular || total != v.total || g != r || total != r+boolSpacing(a >= 0) {
			t.Fatal(v, r, a, g, total)
		}
		checkInlineWords(t, x, r, a)
		const m, k = 3, 8192
		left := spacingSource(v.slots, m, k)
		right := make([]int8, k*4)
		for j := range right {
			right[j] = int8(71*j + j/49)
		}
		q := checkInlineProducts(t, left, right, m, k, oracle4(left, right, m, k))
		if q[0].Stats().Groups != g*m || q[1].Stats().Groups != total*m {
			t.Fatal(v, q[0].Stats(), q[1].Stats())
		}
		w, out := make([]uint32, q[1].WorkLen4()), make([]int32, m*4)
		if testing.AllocsPerRun(3, func() { _ = q[1].Mul4(out, right, w) }) != 0 {
			t.Fatal("inline product allocation")
		}
	}
}

// Sweep every transition, every low value in every field, and both
// segment endpoints. The large support cases stress the 112-slot
// bound, the maximum group count and the absolute/tail fallbacks.
func TestSpacingInlineFields(t *testing.T) {
	for _, width := range []int{128, 512} {
		for cut := range 8 {
			for low := range width {
				var x [8]uint32
				for j := 1; j < 8; j++ {
					z := low
					if j > cut {
						z += width
					}
					x[j] = uint32(j+z) << 20
				}
				for i := range x {
					x[i] |= uint32((i+1)*877 + low)
				}
				for range 2 {
					// Exercise the complete field layout, even when the
					// matcher would choose an ordinary group instead.
					var words [6]uint32
					tag := putInlineSpacing(words[:], x[:], width == 512)
					slots := inlineSpacingRegular(words[:])
					if width == 512 {
						slots = inlineSpacingLong(words[:], tag)
					}
					for j, v := range x {
						if v>>20 != slots[j] {
							t.Fatal(width, cut, low, j, x, slots)
						}
					}
					shift := uint32(4095) - (x[7] >> 20)
					for j := range x {
						x[j] += shift << 20
					}
				}
			}
		}
	}
	for _, step := range []int{1, 2, 5, 7, 8, 13, 16, 34, 37, 38, 39, 66, 144, 263} {
		var x []uint32
		for j := 0; j < 4096; j += step {
			x = append(x, uint32(j)<<20|uint32(j*7919+61)&65535)
		}
		for _, allow := range []bool{false, true} {
			g, a := chooseInlineSpacing(x, allow)
			checkInlineWords(t, x, g, a)
		}
	}
	var bins []uint32
	for i := range 16 {
		for j := range 7 {
			bins = append(bins, uint32(263*i+j)<<20|uint32(i*11+j+1))
		}
	}
	g, a := chooseInlineSpacing(bins, true)
	if g != 0 || a < 0 || len(bins) != 112 {
		t.Fatal(g, a, len(bins))
	}
	checkInlineWords(t, bins, 0, -1)
	checkInlineWords(t, bins, g, a)
}

func checkInlineProducts(t *testing.T, a, b []int8, m, k int, want []int32) [2]*InlineSpacing4 {
	t.Helper()
	old, err := PackOctets4(a, m, k, RightPaired8)
	if err != nil {
		t.Fatal(m, k, err)
	}
	var plans [2]*InlineSpacing4
	for i := range plans {
		q, err := PackSpacingInline4(a, m, k, i == 1)
		if err != nil {
			t.Fatal(m, k, i, err)
		}
		plans[i] = q
		s := q.Stats()
		if s.Records != old.Records() || s.Groups < old.Groups() || s.Groups > s.Octets ||
			q.Bytes() != old.Bytes()+4*(old.Groups()-s.Groups) || cap(q.p.sparse) != len(q.p.sparse) ||
			s.Groups-s.Long != plans[0].Stats().Groups || i == 0 && s.Long != 0 {
			t.Fatal("inline accounting", m, k, i, q.Bytes(), old.Bytes(), s)
		}
		out := make([]int32, 4*m+1)
		w := make([]uint32, q.WorkLen4()+1)
		for j := range w {
			w[j] = 0x66553322
		}
		for j, v := range want {
			out[j] = ^v
		}
		out[4*m] = -7777
		if err = q.Mul4(out[:4*m], b, w[:len(w)-1]); err != nil || !slices.Equal(out[:4*m], want) ||
			w[len(w)-1] != 0x66553322 || out[4*m] != -7777 {
			t.Fatal("inline product", m, k, i, s, err)
		}
		if q.Mul4(out, b, w) != ErrShape || q.Mul4(out[:4*m], b[1:], w) != ErrShape ||
			len(w) > 1 && q.Mul4(out[:4*m], b, w[2:]) != ErrShape {
			t.Fatal("inline bounds")
		}
	}
	return plans
}

func TestSpacingInlineProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(523, 7))
	for _, k := range []int{1, 2, 3, 4, 7, 11, 65, 267, 2048, 4095, 8191, 8192, 8193, 16385, 24577, 131071} {
		const m = 8
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range a {
			if rng.IntN(1<<uint(j/k)) == 0 {
				a[j] = int8(rng.Uint32())
			}
		}
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		checkInlineProducts(t, a, b, m, k, oracle4(a, b, m, k))
		clear(a)
		checkInlineProducts(t, a, b, m, k, make([]int32, m*4))
	}
	if q, err := PackSpacingInline4(nil, 1, 1, true); err != ErrShape || q != nil {
		t.Fatal("inline shape")
	}
}
