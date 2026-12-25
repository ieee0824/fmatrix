//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate all possible 8-sets and disjoint pairs of 8-sets. No
// assumptions about order, adjacency, the walk, or high patterns.
func TestSpacingAllSubsets(t *testing.T) {
	for _, universe := range [][18]uint32{
		{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 256, 257, 258, 390, 391},
		{0, 63, 127, 159, 226, 254, 389, 390, 391, 486, 611, 699, 703, 781, 804, 1030, 1031, 1212},
		{2765, 2920, 2999, 3064, 3065, 3102, 3118, 3282, 3388, 3493, 3596, 3756, 3897, 3999, 4004, 4079, 4093, 4095},
	} {
		for _, span := range []uint32{390, 1030} {
			best := make([]byte, 1<<len(universe))
			for mask := 1; mask < len(best); mask++ {
				n := bits.OnesCount(uint(mask))
				switch n {
				case 8:
					lo, hi := bits.TrailingZeros(uint(mask)), bits.Len(uint(mask))-1
					if universe[hi]-universe[lo] <= span {
						best[mask] = 1
					}
				case 16:
					tail := mask & (mask - 1)
					for sub := tail; sub != 0; sub = (sub - 1) & tail {
						if bits.OnesCount(uint(sub)) == 8 && best[sub] == 1 && best[mask^sub] == 1 {
							best[mask] = 2
							break
						}
					}
				}
				var raw [18]uint32
				at := 0
				for left := mask; left != 0; left &= left - 1 {
					i := bits.TrailingZeros(uint(left))
					raw[at] = universe[i] << 20
					at++
					best[mask] = max(best[mask], best[mask^(1<<i)])
				}
				c := chooseSpacing(raw[:n], span)
				if c.regular+c.wide != int(best[mask]) {
					t.Fatal(span, universe, mask, c, best[mask])
				}
			}
		}
	}
}

// Enumerate every nondecreasing sequence of high nibbles. Exercise
// all 1024 ids, extreme lows, the segment limit and both weight bytes.
func TestSpacingCodewords(t *testing.T) {
	var table [1024]uint32
	var hi [8]uint32
	var visit func(int)
	total, small := 0, 0
	visit = func(i int) {
		if i < 8 {
			for v := hi[i-1]; v < 16; v++ {
				hi[i] = v
				visit(i + 1)
			}
			return
		}
		var x, want [8]uint32
		var code uint32
		start := uint32(0)
		if total%2 != 0 {
			start = 4095 - 7 - (hi[7]*64 + 63)
		}
		want[0] = start
		for j := 1; j < 8; j++ {
			lo := uint32(9 * j)
			if total%3 == 0 {
				lo = 0
			}
			want[j] = start + uint32(j) + 64*hi[j] + lo
			code |= hi[j] << (4 * (j - 1))
		}
		for j, pos := range want {
			x[j] = pos<<20 | uint32((total*7919+j*871)&65535)
		}
		id := total & 1023
		table[id] = code
		var y [7]uint32
		y[6] = 0xaced0001
		if len(putSpacing(y[:], x[:], id)) != 1 || y[6] != 0xaced0001 || spacingHigh(x[:]) != code {
			t.Fatal(total, x, y)
		}
		if got := spacingWide(y[:], table[:]); got != want {
			t.Fatal(total, want, got)
		}
		for j, record := range x {
			weight := y[1+j/2] >> uint((j&1)*8)
			if weight&255|((weight>>8)&0xff00) != record&65535 {
				t.Fatal(total, j, record)
			}
		}
		total++
		if hi[7] < 6 {
			small++
		}
	}
	visit(1)
	if total != 170544 || small != 792 {
		t.Fatal(total, small)
	}
}

func spacingSource(positions []int, m, k int) []int8 {
	a := make([]int8, m*k)
	for i := range m {
		for j, u := range positions {
			t := i*k + 4*(u/2) + u%2
			a[t] = int8(93*j+202*i) | 1
			a[t+2] = int8(-128 + 47*j - 68*i)
		}
	}
	return a
}

func spacingProduct(t *testing.T, q *Spacing4, b []int8, want []int32) {
	t.Helper()
	w := make([]uint32, q.WorkLen4()+1)
	out := make([]int32, len(want)+1)
	for i := range w {
		w[i] = 0x72b433a1
	}
	for i, v := range want {
		out[i] = ^v
	}
	out[len(want)] = 123456
	if err := q.Mul4(out[:len(want)], b, w[:len(w)-1]); err != nil || !slices.Equal(out[:len(want)], want) ||
		w[len(w)-1] != 0x72b433a1 || out[len(want)] != 123456 {
		t.Fatal("spacing product", q.stats, err)
	}
	if len(w) > 1 && q.Mul4(out[:len(want)], b, w[2:]) != ErrShape || q.Mul4(out, b, w) != ErrShape ||
		q.Mul4(out[:len(want)], b[1:], w) != ErrShape {
		t.Fatal("spacing workspace bounds")
	}
}

func spacingPlans(t *testing.T, a, b []int8, m, k int, want []int32) [4]*Spacing4 {
	t.Helper()
	baseline, err := PackOctets4(a, m, k, RightPaired8)
	if err != nil {
		t.Fatal(m, k, err)
	}
	var plans [4]*Spacing4
	for mode := range 4 {
		q, err := PackSpacing4(a, m, k, mode)
		if err != nil {
			t.Fatal(m, k, mode, err)
		}
		if q.Bytes() != baseline.Bytes()+4*(baseline.Groups()-q.stats.Groups+q.stats.Patterns) ||
			baseline.Records() != q.stats.Records || q.stats.Groups < baseline.Groups() ||
			q.stats.Groups > q.stats.Octets || q.stats.Wide > q.stats.Groups || q.stats.Patterns > q.stats.Wide ||
			mode == Spacing390 && q.stats.Patterns > 792 || mode == SpacingControl && q.stats.Groups != baseline.Groups() ||
			len(q.high) != cap(q.high) || len(q.p.sparse) != cap(q.p.sparse) {
			t.Fatal(m, k, mode, baseline.Bytes(), q.stats, q.Bytes())
		}
		spacingProduct(t, q, b, want)
		plans[mode] = q
	}
	if plans[2].stats.Groups < plans[1].stats.Groups || plans[3].Bytes() != min(plans[0].Bytes(), plans[1].Bytes(), plans[2].Bytes()) {
		t.Fatal("mode selection", m, k)
	}
	return plans
}

func TestSpacingAnswers(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 390))
	for _, k := range []int{1, 2, 3, 4, 11, 37, 67, 257, 768, 8191, 8192, 8193, 16400, 24577, 131071} {
		const m = 8
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i := range a {
			if rng.IntN(1<<uint(i/k)) == 0 {
				a[i] = int8(rng.Uint32())
			}
		}
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		spacingPlans(t, a, b, m, k, oracle4(a, b, m, k))
	}
	for _, k := range []int{3, 8193, 16400} {
		a, b := make([]int8, 2*k), make([]int8, 4*k)
		spacingPlans(t, a, b, 2, k, make([]int32, 8))
	}
	if q, err := PackSpacing4(nil, 1, 1, Spacing390); q != nil || err != ErrShape {
		t.Fatal("empty input")
	}
	if q, err := PackSpacing4([]int8{1}, 1, 1, 9); q != nil || err != ErrShape {
		t.Fatal("unknown mode")
	}
}

func TestSpacingPatternCost(t *testing.T) {
	for _, v := range []struct {
		m                            int
		slots                        []int
		groups, wide, patterns, gain int
	}{
		{1, []int{0, 64, 128, 192, 256, 320, 384, 390}, 1, 1, 1, 0},
		{16, []int{0, 64, 128, 192, 256, 320, 384, 390}, 16, 16, 1, 60},
		{1, []int{0, 250, 258, 266, 274, 282, 290, 298, 306, 314, 322, 330, 338, 346, 354, 650}, 2, 2, 2, -4},
		{1, []int{0, 8, 16, 24, 32, 40, 48, 56, 130, 194, 195, 196, 197, 256, 257, 258}, 2, 0, 0, 0},
	} {
		const k = 2048
		a := spacingSource(v.slots, v.m, k)
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = int8(97*i + 1)
		}
		q := spacingPlans(t, a, b, v.m, k, oracle4(a, b, v.m, k))
		if s := q[1].Stats(); s.Groups != v.groups || s.Wide != v.wide || s.Patterns != v.patterns || q[0].Bytes()-q[1].Bytes() != v.gain {
			t.Fatal(v, s, q[0].Bytes(), q[1].Bytes())
		}
		dst, w := make([]int32, v.m*4), make([]uint32, q[1].WorkLen4())
		if testing.AllocsPerRun(3, func() { _ = q[1].Mul4(dst, b, w) }) != 0 {
			t.Fatal("product allocates")
		}
	}
}

func TestSpacingOverflow(t *testing.T) {
	const m, k = 1025, 2048
	a, b := make([]int8, m*k), make([]int8, 4*k)
	for j := range b {
		b[j] = int8(j*333 - 128)
	}
	// Seven high values between 4 and 15, sorted by design. Widths
	// beyond the guaranteed range force the large-book fallback.
	var pos [8]int
	var emit func(int, int)
	count := 0
	emit = func(i, lo int) {
		if i == 8 {
			copy(a[count*k:], spacingSource(pos[:], 1, k))
			count++
			return
		}
		for u := lo; u <= 15 && count < m; u++ {
			pos[i] = 64*u + 9*i
			emit(i+1, u)
		}
	}
	emit(1, 4)
	if count != m {
		t.Fatal(count)
	}
	q := spacingPlans(t, a, b, m, k, oracle4(a, b, m, k))
	if !q[2].stats.Overflow || !q[3].stats.Overflow || q[2].stats.Mode != Spacing390 ||
		q[2].Bytes() != q[1].Bytes() {
		t.Fatal("overflow", q[2].stats, q[3].stats)
	}
}
