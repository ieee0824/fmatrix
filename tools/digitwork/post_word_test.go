package digitwork

import (
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// One auxiliary word certifies 16 triples for one output column. The
// order x0,y0,x1,y1,... matters: if y is the first error, x is correct.
const (
	postWordK     = 1024
	postWordB     = 203
	postWordR     = postWordB/2 + 4
	postWordLimit = 4*postWordB - postWordR - 1
)

type postWordVector [postWordK]int8
type postWordPanel [16][3]postWordVector
type postWordOutput [16][3]int

func postWordAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Negative entries and all carries wrap in Z/(2^64). In particular, do
// not truncate each digit to two bits before summing.
func postWordPack(out postWordOutput) uint64 {
	var v uint64
	for i, triple := range out {
		v += uint64(triple[0]) << (4 * i)
		v += uint64(triple[1]) << (4*i + 2)
	}
	return v
}

// Entries 1..121 suffice for the 243 signed five-trit codes. Every
// nonzero positive code is 3^j plus a smaller signed code.
func postWordTable(a []uint64) (table [122]uint64) {
	p := 1
	for _, x := range a {
		table[p] = x
		for i := 1; i <= (p-1)/2; i++ {
			table[p+i] = x + table[i]
			table[p-i] = x - table[i]
		}
		p *= 3
	}
	return
}

func postWordEntry(table *[122]uint64, code int) uint64 {
	if code < 0 {
		return -table[-code]
	}
	return table[code]
}

func TestPostWordCodes(t *testing.T) {
	// The high bit, signed wraps, and every legal tail length are covered.
	a := []uint64{1 << 63, ^uint64(0), 0x8af2d39be4438721, 1 << 62, 0x4000101020304050}
	size := 1
	for n := 1; n <= len(a); n++ {
		size *= 3
		table := postWordTable(a[:n])
		for k := 0; k < size; k++ {
			var want uint64
			code, rest, p := 0, k, 1
			for _, x := range a[:n] {
				d := rest%3 - 1
				rest /= 3
				want += uint64(d) * x
				code += d * p
				p *= 3
			}
			if got := postWordEntry(&table, code); got != want {
				t.Fatalf("n=%d code=%d: got %x want %x", n, code, got, want)
			}
		}
	}
}

func postWordProduct(a *postWordPanel, b *postWordVector) uint64 {
	var packed [postWordK]uint64
	for i := range a {
		for d := 0; d < 2; d++ {
			for k, x := range a[i][d] {
				packed[k] += uint64(x) << (4*i + 2*d)
			}
		}
	}
	var value uint64
	for left := 0; left < postWordK; left += 5 {
		end := min(left+5, postWordK)
		code := 0
		for k := end - 1; k >= left; k-- {
			code = code*3 + int(b[k])
		}
		table := postWordTable(packed[left:end])
		value += postWordEntry(&table, code)
	}
	return value
}

func postWordSupport(x *postWordVector) (w int, mask [postWordK / 64]uint64) {
	for k, v := range x {
		if v != 0 {
			w++
			mask[k/64] |= uint64(1) << (k % 64)
		}
	}
	return
}

type postWordResult struct {
	rawEqual, checkedEqual                  bool
	intersections, excluded, primaryRejects int
}

func postWordTrial(t *testing.T, a *postWordPanel, b *postWordVector) postWordResult {
	t.Helper()
	const base = postWordB
	var truth, got postWordOutput
	var unsafe [16]bool
	var result postWordResult
	wb, mb := postWordSupport(b)
	for i := range a {
		var measured float32
		budget := 0
		for k, y := range b {
			packed := 0
			for d := 2; d >= 0; d-- {
				v := int(a[i][d][k])
				truth[i][d] += v * int(y)
				packed = base*packed + v
			}
			budget += postWordAbs(packed)
			measured += float32(packed) * float32(y)
		}
		// A modular match alone cannot certify the primary SGEMM.
		z := int(measured)
		if budget+postWordAbs(z) > 1<<25 {
			result.primaryRejects++
			unsafe[i] = true
			continue
		}
		exact := truth[i][0] + base*(truth[i][1]+base*truth[i][2])
		if z != exact {
			t.Fatalf("i=%d accepted inexact primary %d, want %d", i, z, exact)
		}
		quotient := func(divisor int) int {
			const bias = float32(1.5 * (1 << 23))
			inv := float32(1) / float32(divisor)
			return int((bias + float32(measured*inv)) - bias)
		}
		p, q := quotient(base), quotient(base*base)
		got[i] = [3]int{z - base*p, p - base*q, q}
		for d := 0; d < 2; d++ {
			if postWordAbs(got[i][d]) > postWordR {
				t.Fatalf("i=%d d=%d provisional digit out of range", i, d)
			}
			wa, ma := postWordSupport(&a[i][d])
			if min(wa, wb) <= postWordLimit {
				continue
			}
			result.intersections++
			overlap := 0
			for j, word := range ma {
				overlap += bits.OnesCount64(word & mb[j])
			}
			if overlap > postWordLimit {
				unsafe[i] = true
			}
		}
	}
	v := postWordProduct(a, b)
	if v != postWordPack(truth) {
		t.Fatal("table product does not equal the packed direct product")
	}
	result.rawEqual = v == postWordPack(got)
	// Recompute the entire unsafe triple, including its upper digit.
	// Its old contribution might have cancelled another group's error.
	for i, bad := range unsafe {
		if bad {
			result.excluded++
			got[i] = truth[i]
		}
	}
	result.checkedEqual = v == postWordPack(got)
	if !result.checkedEqual {
		// A simple bounded fallback for a failed packet. The reference
		// products computed above stand in for these local recomputations.
		for i, bad := range unsafe {
			if !bad {
				got[i] = truth[i]
			}
		}
	}
	if got != truth {
		t.Fatalf("false acceptance: got %v, want %v", got, truth)
	}
	return result
}

func TestPostWordFirstDifference(t *testing.T) {
	// At the first wrong digit the error is a nonzero multiple of b,
	// including when that digit is a middle result. The preceding low
	// digit has already been proved correct. Even the last slot retains
	// two bits of the error. Later slots cannot alter these two bits.
	if postWordLimit != 706 {
		t.Fatal(postWordLimit)
	}
	for j := 0; j < 32; j++ {
		for delta := -postWordLimit - postWordR; delta <= postWordLimit+postWordR; delta++ {
			if delta == 0 || delta%postWordB != 0 {
				continue
			}
			packed := uint64(delta) << (2 * j)
			if (packed>>(2*j))&3 == 0 {
				t.Fatalf("invisible error at slot %d: %d", j, delta)
			}
		}
	}
}

func TestPostWordProducts(t *testing.T) {
	rng := rand.New(rand.NewSource(2031024))
	var a postWordPanel
	var b postWordVector
	fill := func(x *postWordVector) {
		for i := range x {
			x[i] = int8(rng.Intn(3) - 1)
		}
	}
	for trial := 0; trial < 32; trial++ {
		for i := range a {
			for d := range a[i] {
				fill(&a[i][d])
			}
		}
		fill(&b)
		postWordTrial(t, &a, &b)
	}
}

func TestPostWordRecheck(t *testing.T) {
	var a postWordPanel
	var b postWordVector
	for k := range b {
		b[k] = 1
	}
	for k := 0; k < 711; k++ {
		a[15][1][k] = 1
	}
	// y=711 becomes s=-101, t=4. Their difference 812 in slot 31
	// vanishes modulo 2^64. A successful raw comparison is insufficient.
	if s := postWordTrial(t, &a, &b); !s.rawEqual || !s.checkedEqual || s.excluded != 1 || s.primaryRejects != 0 {
		t.Fatal("last digit", s)
	}
	a[14] = a[15]
	a[15] = [3]postWordVector{}
	for k := 0; k < 204; k++ {
		if k < 203 {
			a[15][0][k] = -1
		}
		a[15][1][k] = 1
	}
	// (0,711,0),(-203,204,0) become (0,-101,4),(0,0,1).
	// The first error hides the second until the unsafe triple is fixed.
	if s := postWordTrial(t, &a, &b); !s.rawEqual || s.checkedEqual || s.excluded != 1 || s.primaryRejects != 0 {
		t.Fatal("cancelling errors", s)
	}
	a = postWordPanel{}
	for k := range b {
		a[0][2][k] = 1
	}
	if s := postWordTrial(t, &a, &b); s.primaryRejects != 1 || s.excluded != 1 {
		t.Fatal("primary range must be checked independently", s)
	}
	a = postWordPanel{}
	for k := range b {
		if k < 720 {
			b[k] = 1
		} else {
			b[k] = 0
		}
		if k >= postWordK-720 {
			a[0][0][k] = 1
		}
	}
	// Both supports are large, but only 416 coordinates intersect.
	if s := postWordTrial(t, &a, &b); s.intersections != 1 || s.excluded != 0 || s.checkedEqual {
		t.Fatal("actual intersection", s)
	}
}

// Exact positive-coefficient recurrence for P(Bin(n,a/d) > limit).
func postWordTail(n, limit, a, d int) *big.Rat {
	power := func(x int) *big.Int {
		return new(big.Int).Exp(big.NewInt(int64(x)), big.NewInt(int64(n)), nil)
	}
	var sum big.Int
	term := power(a)
	for j := n; j > limit; j-- {
		sum.Add(&sum, term)
		term.Mul(term, big.NewInt(int64(j*(d-a))))
		term.Quo(term, big.NewInt(int64((n-j+1)*a)))
	}
	return new(big.Rat).SetFrac(&sum, power(d))
}

func TestPostWordCosts(t *testing.T) {
	const rows, cols, k = 1536, 1536, postWordK
	const groups = rows / 3
	const packets = groups / 16
	const primaryMAC = groups * k * cols
	const comparisons = packets * cols
	const lowCells = 2 * groups * cols
	// Charge the table from scratch for each inner block and each word.
	// Its zero and positive singletons need no addition. The column
	// code is computed once per block and reused for all packets.
	var blocks, constructed, additions, references int
	for left := 0; left < k; left += 5 {
		n := min(5, k-left)
		s := 1
		for j := 0; j < n; j++ {
			s *= 3
		}
		entries := (s - 1) / 2
		constructed += packets * entries
		additions += packets * (entries - n)
		references += packets * cols
		blocks++
	}
	if primaryMAC != 805306368 || comparisons != 49152 || lowCells != 1572864 ||
		blocks != 205 || constructed != 791168 || additions != 758400 || references != 10076160 {
		t.Fatalf("MAC=%d comparisons=%d digits=%d blocks=%d entries=%d table adds=%d lookups=%d",
			primaryMAC, comparisons, lowCells, blocks, constructed, additions, references)
	}
	t.Logf("main MAC=%d auxiliary dense MAC=0 table adds=%d signed lookups=%d codes=%d comparisons=%d",
		primaryMAC, additions, references, blocks*cols, comparisons)

	// Each low or middle cell uses two independent supports. Overlap
	// is Bin(k,4/9); its tail already includes both marginal tests.
	p := postWordTail(k, postWordLimit, 2, 3)
	both := new(big.Rat).Mul(p, p)
	overlap := postWordTail(k, postWordLimit, 4, 9)
	scale := big.NewRat(lowCells, 1)
	screened, _ := new(big.Rat).Mul(both, scale).Float64()
	excluded, _ := new(big.Rat).Mul(overlap, scale).Float64()
	if screened < 5002.53063 || screened > 5002.53065 || excluded < 1.19339e-50 || excluded > 1.19341e-50 {
		t.Fatalf("expected intersections=%g unsafe digits=%g", screened, excluded)
	}
	t.Logf("expected support intersections=%.6f, AND-popcounts=%.3f, unsafe digits=%.6g",
		screened, screened*(k/64), excluded)
}
