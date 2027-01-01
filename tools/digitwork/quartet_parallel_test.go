package digitwork

import (
	"math/rand"
	"testing"
)

// Sixteen quartets share four words in the 96-word layout and five in
// the 120-word layout. No code from the timed kernels is used here.
type qparRows [16][4]int
type qparWords [9]uint64

func qparPack(a *qparRows) (v qparWords) {
	for i, row := range a {
		y, z, h := row[1], row[2], row[3]
		v[i/4] += uint64(y+57*z+2449*h) << (15 * (i % 4))
		v[4] += uint64(y+10*z+100*h) << (4 * i)
		v[5+i/4] += uint64(z+266*h) << (16 * (i % 4))
	}
	return
}

func qparFloor(n, d int) int {
	q := n / d
	if n%d < 0 {
		q--
	}
	return q
}

// For provisional quotients p,q,r the carries are a=p-(y+25z+625h),
// c=q-(z+25h), d=r-h. The difference packs a+32c+1024d, including
// possible carries across quartets.
func qparCompact(primary [16]int, v qparWords, w *qparRows, direct func(i, digit int) int) (out qparRows) {
	for g := 0; g < 4; g++ {
		word := -v[g]
		var quot [4][4]int
		for j := 0; j < 4; j++ {
			z := primary[4*g+j]
			p, q, r := qparFloor(z, 25), qparFloor(z, 625), qparFloor(z, 15625)
			quot[j] = [4]int{z, p, q, r}
			word += uint64(p+32*q+1024*r+16*(1+32+1024)) << (15 * j)
		}
		for j, q := range quot {
			i, prev := 4*g+j, 0
			for digit := 0; digit < 3; digit++ {
				shift := 15*j + 5*digit
				c := int((word>>shift)&31) - 16
				x := q[digit] - 25*q[digit+1] + 25*c - prev
				if w[i][digit]+postWordAbs(x) >= 800 {
					// The first incorrect carry differs by a multiple of
					// 32. Remove its spill before reading later fields.
					truth := direct(i, digit)
					delta := (truth - x) / 25
					word -= uint64(delta) << shift
					c += delta
					x = truth
				}
				out[i][digit], prev = x, c
			}
			out[i][3] = q[3] - prev
		}
	}
	return
}

// With bases 129,10,10 the three carries fit in 4,8,8 signed bits.
// Both the last nibble and the last byte may use bit 63.
func qparFixed(primary [16]int, v qparWords) (out qparRows) {
	low := uint64(0x8888888888888888) - v[4]
	var high [4]uint64
	var quot [16][3]int
	for g := range high {
		high[g] = uint64(0x8080808080808080) - v[5+g]
	}
	for i, z := range primary {
		p, q, r := qparFloor(z, 129), qparFloor(z, 1290), qparFloor(z, 12900)
		quot[i] = [3]int{p, q, r}
		low += uint64(p) << (4 * i)
		high[i/4] += uint64(q+256*r) << (16 * (i % 4))
	}
	for i, z := range primary {
		p, q, r := quot[i][0], quot[i][1], quot[i][2]
		a := int((low>>(4*i))&15) - 8
		pair := high[i/4] >> (16 * (i % 4))
		c, d := int(pair&255)-128, int((pair>>8)&255)-128
		out[i] = [4]int{z - 129*p + 129*a, p - 10*q + 10*c - a, q - 10*r + 10*d - c, r - d}
	}
	return
}

func qparPrimary(x [4]int) (int, int) {
	return x[0] + 25*x[1] + 625*x[2] + 15625*x[3], x[0] + 129*x[1] + 1290*x[2] + 12900*x[3]
}

func TestQuartetParallelBoundary(t *testing.T) {
	// Every X in [-1024,1024] is attainable with W=|X|. At X=400 the
	// tentative digit is -400, so equality in the guard must not pass.
	// An uncorrected spill would also corrupt the next zero slot.
	for slot := 0; slot < 12; slot++ {
		i, d := 12+slot/3, slot%3
		for x := -1024; x <= 1024; x++ {
			var want, w qparRows
			var main [16]int
			want[i][d], w[i][d] = x, postWordAbs(x)
			main[i], _ = qparPrimary(want[i])
			probes := 0
			got := qparCompact(main, qparPack(&want), &w, func(row, digit int) int {
				if row != i || digit != d {
					t.Fatalf("slot=%d x=%d spurious repair at (%d,%d)", slot, x, row, digit)
				}
				probes++
				return x
			})
			if got != want || probes > 1 || (probes == 1) != (postWordAbs(x) >= 400) {
				t.Fatalf("slot=%d x=%d probes=%d got=%v", slot, x, probes, got)
			}
		}
	}
}

func TestQuartetParallelFixedRanges(t *testing.T) {
	// Exhaust each transition, including every possible incoming carry.
	for _, s := range [][5]int{{0, 0, 129, -8, 7}, {-8, 7, 10, -104, 103}, {-104, 103, 10, -113, 112}} {
		lo, hi := 1024, -1024
		for prev := s[0]; prev <= s[1]; prev++ {
			for x := -1024; x <= 1024; x++ {
				c := qparFloor(x+prev, s[2])
				lo, hi = min(lo, c), max(hi, c)
			}
		}
		if lo != s[3] || hi != s[4] {
			t.Fatalf("transition %v: got [%d,%d]", s, lo, hi)
		}
	}
	// Rotate the sixteen sign patterns across all physical slots.
	for phase := 0; phase < 16; phase++ {
		var want qparRows
		var main [16]int
		for i := range want {
			for d := range want[i] {
				want[i][d] = 1024 * (2*(((i+phase)>>d)&1) - 1)
			}
			_, main[i] = qparPrimary(want[i])
		}
		if got := qparFixed(main, qparPack(&want)); got != want {
			t.Fatalf("phase=%d got=%v want=%v", phase, got, want)
		}
	}
}

func TestQuartetParallelProducts(t *testing.T) {
	const k = 1024
	if k*(1+25+625+15625) > 1<<24 || k*(1+129+1290+12900) > 1<<24 {
		t.Fatal("binary32 accumulation budget exceeded")
	}
	rng := rand.New(rand.NewSource(1291024))
	trit := func() int { return rng.Intn(3) - 1 }
	for trial := 0; trial < 16; trial++ {
		var want, w qparRows
		var raw [2][16]float32
		var sums qparWords
		for left := 0; left < k; left += 5 {
			n, code, power := min(5, k-left), 0, 1
			var packed [9][5]uint64
			for j := 0; j < n; j++ {
				b := trit()
				if trial < 3 {
					b = 1
				}
				code, power = code+b*power, 3*power
				var a qparRows
				for i := range a {
					for d := range a[i] {
						x := trit()
						if trial < 2 {
							x = 1 - 2*trial
						} else if trial == 2 {
							x = 1 - 2*((i+d)&1)
						}
						a[i][d] = x
						want[i][d] += x * b
						w[i][d] += postWordAbs(x)
					}
					u, v := qparPrimary(a[i])
					raw[0][i] += float32(u * b)
					raw[1][i] += float32(v * b)
				}
				for g, word := range qparPack(&a) {
					packed[g][j] = word
				}
			}
			for g := range packed {
				table := postWordTable(packed[g][:n])
				sums[g] += postWordEntry(&table, code)
			}
		}
		if sums != qparPack(&want) {
			t.Fatalf("trial=%d signed table sum disagrees with direct products", trial)
		}
		var compact, fixed [16]int
		for i, x := range want {
			u, v := qparPrimary(x)
			compact[i], fixed[i] = int(raw[0][i]), int(raw[1][i])
			if compact[i] != u || fixed[i] != v {
				t.Fatalf("trial=%d row=%d inexact main product", trial, i)
			}
		}
		direct := func(i, d int) int { return want[i][d] }
		if got := qparCompact(compact, sums, &w, direct); got != want {
			t.Fatalf("96 words trial=%d got=%v want=%v", trial, got, want)
		}
		if got := qparFixed(fixed, sums); got != want {
			t.Fatalf("120 words trial=%d got=%v want=%v", trial, got, want)
		}
	}
}

func TestQuartetParallelCosts(t *testing.T) {
	const k, n, groups = 1024, 1536, 1536 / 4
	if groups*k*n != 603979776 {
		t.Fatal("unexpected primary MAC count")
	}
	for _, s := range [][3]int{{groups / 4, 30228480, 2275200}, {groups/16 + groups/4, 37785600, 2844000}} {
		refs, adds := 0, 0
		for left := 0; left < k; left += 5 {
			w, codes := min(5, k-left), 1
			for i := 0; i < w; i++ {
				codes *= 3
			}
			refs += s[0] * n
			adds += s[0] * ((codes-1)/2 - w)
		}
		if refs != s[1] || adds != s[2] {
			t.Fatalf("words=%d references=%d table additions=%d", s[0], refs, adds)
		}
	}

	// W+X has increments (0,1,2) with weights (5,2,2). X+K uses
	// (2,5,2). Positive recurrences avoid subtracting tails from one.
	tail := func(k, a, b, threshold int) float64 {
		p := make([]float64, 2*k+3)
		p[2] = 1
		for i := 1; i <= k; i++ {
			for j := 2*i + 2; j >= 2; j-- {
				p[j] = (float64(a)*p[j] + float64(b)*p[j-1] + 2*p[j-2]) / 9
			}
		}
		var sum float64
		for _, x := range p[threshold+2:] {
			sum += x
		}
		return 2 * sum
	}
	// If |x|,|y|,|z| <= 383, all three true carries are in [-16,15].
	// Charge up to three probes for a quartet violating this condition.
	const cells = 3 * groups * n
	large := 3 * cells * tail(k, 2, 5, k+384)
	probes := cells*tail(k, 5, 2, 800) + large
	if probes < 18.15038 || probes > 18.15039 || large > 5.25e-67 {
		t.Fatalf("expected probes <= %.12g, large-digit charge %.12g", probes, large)
	}
	// Radix 32. If all four W+|X| <= 992, the main observation
	// passes because 992*(1+32+1024+32768) <= 2^25. Separately,
	// a slow packet needs a large support or a digit outside [-124,124].
	for _, tc := range []struct {
		k          int
		main, slow float64
	}{{1024, 3.149e-24, .009125}, {1152, 5.388e-9, .064692}} {
		main := 4 * groups * n * tail(tc.k, 5, 2, 993)
		w, _ := postWordTail(tc.k, 892, 2, 3).Float64()
		slow := cells * (w + tail(tc.k, 2, 5, tc.k+125))
		if main <= 0 || main > tc.main || slow <= 0 || slow > tc.slow {
			t.Fatalf("K=%d primary rejects <= %g slow packets <= %g", tc.k, main, slow)
		}
	}
}

// This test starts from exact primary integers. A binary32 product at
// radix 32 also needs the post-accumulation precision check.
func TestQuartetParallelPowerOfTwo(t *testing.T) {
	const ones uint64 = (1<<60 - 1) / 31
	check := func(want [4][4]int) (bool, bool) {
		var main [4]int
		word := 4 * ones
		peak := 0
		for i, row := range want {
			x, y, z, h := row[0], row[1], row[2], row[3]
			peak = max(peak, postWordAbs(x), postWordAbs(y), postWordAbs(z))
			m := x + 32*(y+32*(z+32*h))
			main[i] = m
			p, q, r := m>>5, m>>10, m>>15
			word += uint64(p+32*q+1024*r-y-64*z-3072*h) << (15 * i)
		}
		if word&(24*ones) != 0 {
			if peak <= 124 {
				t.Fatalf("missed normal path for %v", want)
			}
			return false, false
		}
		var got [4][4]int
		for i, m := range main {
			w := word >> (15 * i)
			a, c, d := int(w&7)-4, int((w>>5)&7)-4, int((w>>10)&7)-4
			got[i] = [4]int{m&31 + 32*a, (m>>5)&31 + 32*c - a, (m>>10)&31 + 32*d - c, (m >> 15) - d}
		}
		if peak <= 892 && got != want {
			t.Fatalf("false acceptance: got %v want %v", got, want)
		}
		return true, got == want
	}

	// Choose the least possible supports W=|X|. A single digit may
	// occupy any slot and may spill across a quartet boundary.
	for slot := 0; slot < 12; slot++ {
		for x := -892; x <= 892; x++ {
			var want [4][4]int
			want[slot/3][slot%3] = x
			check(want)
		}
	}
	rng := rand.New(rand.NewSource(321152))
	for n := 0; n < 1024; n++ {
		var want [4][4]int
		for i := range want {
			for j := 0; j < 3; j++ {
				want[i][j] = rng.Intn(249) - 124
			}
			want[i][3] = rng.Intn(2305) - 1152
		}
		check(want)
	}
	// At W=893 the mask alone accepts y=131 in place of -893,
	// or y=-131 in place of 893. The support cutoff is sharp.
	for _, row := range [][4]int{{-128, -893, 0, 0}, {127, 893, 0, 0}} {
		for i := 0; i < 4; i++ {
			var want [4][4]int
			want[i] = row
			if accepted, correct := check(want); !accepted || correct {
				t.Fatalf("missing out-of-range alias in quartet %d: %v", i, row)
			}
		}
	}
}
