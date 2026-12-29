package factorgrid

import (
	"math/rand"
	"slices"
	"testing"
)

// Test-only references. No binomial, subsetBand, place, differences, or
// production colex helpers. The dense product is for small cases.
func bandOracleMasks(k, lo, hi int) []uint64 {
	if k < 0 || k > 64 || lo < 0 || hi < lo || hi > k {
		panic("invalid oracle band")
	}
	// At a fixed weight, ordering by largest element, then recursively
	// by the remaining elements, is increasing mask (colex) order.
	var result []uint64
	var appendWeight func(int, int, uint64)
	appendWeight = func(limit, need int, x uint64) {
		if need == 0 {
			result = append(result, x)
			return
		}
		for j := need - 1; j < limit; j++ {
			appendWeight(j, need-1, x|uint64(1)<<j)
		}
	}
	for t := hi; t >= lo; t-- {
		appendWeight(k, t, 0)
	}
	return result
}

// bandSlow applies D(a;lo,hi) or its transpose for one RHS. Both input
// and output of the band side have decreasing weights, colex within each.
// Every coefficient is the result of a direct subset test.
func bandSlow(k, a, lo, hi int, x []int64, transpose bool) []int64 {
	if hi > a {
		panic("oracle degree exceeds the input layer")
	}
	layer := bandOracleMasks(k, a, a)
	band := bandOracleMasks(k, lo, hi)
	in, out := len(layer), len(band)
	if transpose {
		in, out = out, in
	}
	if len(x) != in {
		panic("wrong oracle input length")
	}
	y := make([]int64, out)
	for i, z := range band {
		for j, s := range layer {
			if z&^s != 0 {
				continue
			}
			if transpose {
				y[j] += x[i]
			} else {
				y[i] += x[j]
			}
		}
	}
	return y
}

func TestBandInclusion(t *testing.T) {
	rng := rand.New(rand.NewSource(277))
	trials, cells := 0, 0
	for k := 2; k <= 12; k++ {
		for a := 1; a <= k/2; a++ {
			for hi := 0; hi <= a; hi++ {
				for lo := 0; lo <= hi; lo++ {
					b, ok := planBand(k, a, lo, hi)
					if !ok {
						t.Fatal(k, a, lo, hi)
					}
					v := make([]int64, b.order)
					tmp := make([]int64, b.work())
					for _, up := range []bool{false, true} {
						in, out := v, tmp[:b.values]
						if up {
							in, out = out, in
						}
						for i := range tmp {
							tmp[i] = -331
						}
						for i := range v {
							v[i] = 393
						}
						for i := range in {
							in[i] = int64(rng.Uint64())
						}
						want := bandSlow(k, a, lo, hi, in, up)
						io := bandStream{data: v, width: 1}
						b.apply(&io, tmp, up)
						end := b.order
						if up {
							end = 0
						}
						if !slices.Equal(out, want) || io.pos != end {
							t.Fatal(k, a, lo, hi, up, io.pos, end, "got", out[:min(8, len(out))], "want", want[:min(8, len(want))])
						}
						trials++
						cells += len(out)
					}
				}
			}
		}
	}
	t.Log(trials, "directions", cells, "values")
}
func TestBandTightSpace(t *testing.T) {
	b, _ := planBand(16, 8, 0, 2)
	x, w := make([]int64, b.order), make([]int64, b.work())
	for i := range x {
		x[i] = int64(i*i + 1)
	}
	s := bandStream{data: x, width: 1}
	if n := testing.AllocsPerRun(5, func() {
		b.apply(&s, w, false)
		b.apply(&s, w, true)
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}
