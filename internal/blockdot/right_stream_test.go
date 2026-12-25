//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/rowspan"
)

// Inspired by Navarro's two-subset construction. All rows have exactly
// the same number of eligible groups, but selecting by row alone can
// turn the same sixteen underlying octets into 128 unequal ones.
func pairsOfOctets(k, dense, tail int) []int8 {
	a := make([]int8, 64*k)
	for i := range 64 {
		row := a[i*k : (i+1)*k]
		for start := 0; start < len(row); start += 2 * sliceSlots {
			put := func(u int) {
				j := start + 4*(u/2) + (u & 1)
				if j < len(row) {
					row[j] = int8(71*u+7) | 1
				}
				if j+2 < len(row) {
					row[j+2] = int8(97*u+4) | 1
				}
			}
			for _, g := range []int{i / 8, 8 + i%8} {
				for _, base := range []int{0, 16, 32, 48, 199, 215, 231} {
					put(base + g)
				}
				if g < 8 {
					put(128 + g)
				} else {
					put(239 + g)
				}
			}
			if dense > 0 {
				for u := 76; u < 116; u++ {
					put(u)
				}
			}
			if dense > 1 {
				for u := 152; u < 184; u++ {
					put(u)
				}
			}
			for j := range tail {
				put(630 + 83*j)
			}
		}
	}
	return a
}

func checkRightBytes(t *testing.T, a []int8, m, k int) (*Octets4, *Octets4) {
	t.Helper()
	p, err := PackChain4(a, m, k, false, false)
	if err != nil {
		t.Fatal(err)
	}
	left, err := PackOctets4(a, m, k, Base8)
	if err != nil {
		t.Fatal(err)
	}
	q, err := PackOctets4(a, m, k, Right8)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(q.p.dense, p.dense) || q.Records() != len(p.sparse) || cap(q.p.sparse) != len(q.p.sparse) ||
		q.Bytes() != left.Bytes()-4*(q.Groups()-left.Groups()) || q.Groups() < left.Groups() {
		t.Fatal("geometry", m, k, q.Bytes(), left.Bytes())
	}
	raw, extra, enc, ext := p.sparse, p.outside, q.p.sparse, q.p.outside
	fast, loose := 0, 0
	for i, d := range p.desc {
		n, next := nextCount(d, extra)
		tag, following := nextCount(q.p.desc[i], ext)
		extra, ext = next, following
		r, s := tag>>16, tag&65535
		if s+8*r != n {
			t.Fatal("tag", m, k, i, n, r, s)
		}
		var queue rightSlots
		count := 0
		for j := n - 1; j >= 0; j-- {
			if queue.take(raw[j]>>20, nil) {
				count++
			}
		}
		if count != r || bestOctets(raw[:n]) > r {
			t.Fatal("count", i, n, count, r)
		}
		decoded, rest := takeBase8(t, enc, r, s, true)
		for j := 0; j < 8*r; j += 8 {
			slots := [8]uint32(decoded[j : j+8])
			for p := range slots {
				slots[p] >>= 20
			}
			if !validRight(slots) {
				t.Fatal("invalid group", slots)
			}
		}
		if !slices.IsSorted(decoded[8*r:]) {
			t.Fatal("remainder order")
		}
		slices.Sort(decoded)
		if !slices.Equal(decoded, raw[:n]) {
			t.Fatal("changed records", m, k, i)
		}
		fast += r
		loose += s
		raw, enc = raw[n:], rest
	}
	if len(extra)+len(ext)+len(enc)+len(raw) != 0 || fast != q.Groups() || fast*8+loose != q.Records() {
		t.Fatal("unfinished")
	}
	if left.Groups() == q.Groups() && (!slices.Equal(left.p.sparse, q.p.sparse) ||
		!slices.Equal(left.p.desc, q.p.desc) || !slices.Equal(left.p.outside, q.p.outside)) {
		t.Fatal("changed equal-length encoding")
	}
	return left, q
}

func TestRightMixedAndResidual(t *testing.T) {
	for _, k := range []int{512, 8192, 8192 + 509, 8192 + 510, 8192 + 511, 16384} {
		for d := 0; d < 3; d++ {
			for _, tail := range []int{0, 1, 7, 8, 9, 15, 16, 17} {
				a := pairsOfOctets(k, d, tail)
				old, q := checkRightBytes(t, a, 64, k)
				if tail == 0 && k%512 == 0 {
					n := 64 * ((k + 8191) / 8192)
					if old.Groups() != n || q.Groups() != 2*n || q.Records() != 16*n || q.p.DenseSegments() != min(d, 1)*n ||
						q.p.ExtraRanges() != max(d-1, 0)*n {
						t.Fatalf("k=%d dense=%d got %d %d %d %d %d", k, d, old.Groups(), q.Groups(), q.Records(), q.p.DenseSegments(), q.p.ExtraRanges())
					}
				}
			}
		}
	}
}

func TestRightStreams(t *testing.T) {
	rng := rand.New(rand.NewPCG(551, 21))
	for _, k := range []int{1, 2, 3, 25, 127, 254, 511, 512, 513, 769, 8191, 8193, 16003, 24579} {
		const m = 19
		for shift := range 4 {
			src := make([]int8, k*m+shift)
			a := src[shift:]
			for j := range a {
				i := j / k
				if i > 0 && (rng.IntN(1<<(i%10)) == 0 || i%3 == 1 && j%442 < 70) {
					a[j] = int8(rng.Uint32())
				}
			}
			checkRightBytes(t, a, m, k)
		}
	}
}

func TestRightMaskRegions(t *testing.T) {
	var mask slotMask
	rng := rand.New(rand.NewPCG(57, 741))
	for trial := range 2000 {
		width := 1 + rng.IntN(sliceSlots)
		var gaps []rowspan.Run
		for i := rng.IntN(34); i < width; i += rng.IntN(128) + 1 {
			stop := min(width, i+1+rng.IntN(50))
			gaps = append(gaps, rowspan.Run{Start: i, End: stop})
			i = stop
		}
		for i := range mask {
			mask[i] = rng.Uint32() & rng.Uint32() & rng.Uint32()
		}
		without := mask
		for _, r := range gaps {
			excludeDense(&without, r.Start, r.End)
		}
		var q rightSlots
		c := 0
		for i := width - 1; i >= 0; i-- {
			if without[i/32]>>(i%32)&1 != 0 && q.take(uint32(i), nil) {
				c++
			}
		}
		if got := rightScan(&mask, gaps, width, nil); got != c {
			t.Fatal(trial, width, c, got)
		}
	}
}
