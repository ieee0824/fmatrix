//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent suffix DP. Minimize total bytes directly without
// assuming that taking the longest first group is optimal.
func frameOptimum(src []uint32) int {
	best := make([]int, len(src)+1)
	for i := len(src) - 1; i >= 0; i-- {
		best[i] = 4 + best[i+1]
		for j := i + 4; j < len(src) && j <= i+60; j += 4 {
			if (src[j] >> 20) > (src[i]>>20)+255 {
				continue
			}
			best[i] = min(best[i], 4+3*(j-i)+best[j+1])
		}
	}
	return best[0]
}

// Check the congruence argument beyond the particular encoding. The first
// function uses the last slot within a window and rounds the number of
// following records down. The suffix DP explicitly tries all legal lengths.
func TestFrameEndpointRule(t *testing.T) {
	var pos [12]int
	var best [13]int
	cases := 0
	for mask := 0; mask < 1<<len(pos); mask++ {
		n := 0
		for j := range pos {
			if mask>>j&1 != 0 {
				pos[n] = j
				n++
			}
		}
		for b := 1; b <= 8; b++ {
			for c := 0; c <= 5; c++ {
				for _, w := range []int{0, 3, 4, 7, 10} {
					best[n] = 0
					for i := n - 1; i >= 0; i-- {
						best[i] = 1 + best[i+1]
						for j := 1; j <= c && i+b*j < n; j++ {
							if pos[i+b*j]-pos[i] <= w {
								best[i] = min(best[i], 1+best[i+b*j+1])
							}
						}
					}
					got := 0
					for i := 0; i < n; {
						end := i + 1
						for end < n && pos[end]-pos[i] <= w {
							end++
						}
						i += 1 + b*min(c, (end-i-1)/b)
						got++
					}
					if got != best[0] {
						t.Fatal(mask, b, c, w, got, best[0])
					}
					cases++
				}
			}
		}
	}
	t.Logf("%d combinations of supports, strides, caps and radii", cases)
}

func TestFrameEqualBytesDifferentCosts(t *testing.T) {
	slots := []int{0, 10, 20, 30, 40, 256, 257, 258, 259, 260}
	raw := make([]uint32, len(slots))
	for i, v := range slots {
		raw[i] = uint32(v)<<20 | 0x7f80
	}
	if frameGroups(raw) != 1 || frameGroups(raw[5:]) != 1 || frameGroups(raw[1:]) != 2 || frameOptimum(raw) != 32 {
		t.Fatal("same minimum, different number of nonempty groups")
	}
	for start, want := range []int{1, 0} {
		words := make([]uint32, 8)
		copy(words, raw[:start])
		if writeFrames(words[start:], raw[start:])+start != 8 {
			t.Fatal("byte count")
		}
		q := &Octets4{mode: FrameEight, p: &Patch4{Slice4: Slice4{desc: []uint32{10}, sparse: words}}}
		_, _, r, h := q.FrameCounts()
		if r != want+1 || h != start || !slices.Equal(readFrames(t, q), raw) {
			t.Fatal(r, h)
		}
	}
}

func TestFrameOptimal(t *testing.T) {
	var words [16]uint32
	cases := 0
	// Supports are exhaustive; the grids hit both sides of a byte's range.
	for _, step := range []int{1, 16, 31, 32, 51, 63, 64, 65, 255, 256} {
		for mask := 0; mask < 1<<len(words); mask++ {
			n := 0
			for j := range words {
				if mask>>j&1 != 0 {
					words[n] = uint32(4095-(15-j)*step)<<20 | 0x807f
					n++
				}
			}
			x := words[:n]
			if got, want := 4*(n-frameSavings(x)), frameOptimum(x); got != want {
				t.Fatalf("step %d support %x: %d bytes, optimal %d", step, mask, got, want)
			}
			cases++
		}
	}
	t.Logf("%d support/grid combinations", cases)
}

func readFrames(t *testing.T, q *Octets4) []uint32 {
	t.Helper()
	in, extra := q.p.sparse, q.p.outside
	var out []uint32
	for _, d := range q.p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		start := len(out)
		for len(out) < start+n {
			top := in[0]
			base, count := top>>20, int(top>>16&15)
			out = append(out, top&^(15<<16))
			in = in[1:]
			for range count {
				for i := range 4 {
					delta := in[0] >> (8 * i) & 255
					pair := in[1+i/2] >> (8 * (i % 2))
					x, y := pair&255, pair>>16&255
					if delta == 0 || base+delta > 4095 {
						t.Fatal("bad offset")
					}
					out = append(out, (base+delta)<<20|y<<8|x)
				}
				in = in[3:]
			}
		}
		if len(out) != start+n {
			t.Fatal("crossed row or segment")
		}
	}
	if len(in)+len(extra) != 0 {
		t.Fatal("leftover data")
	}
	return out
}

func TestFrameOffsets(t *testing.T) {
	rng := rand.New(rand.NewPCG(124, 95))
	for _, size := range []int{0, 1, 4, 5, 6, 8, 9, 10, 57, 60, 61, 62, 63, 64, 65, 121, 122, 123, 255, 256, 257, 4095, 4096} {
		raw := make([]uint32, size)
		for i := range raw {
			raw[i] = uint32(4096-size+i)<<20 | (rng.Uint32() & 65535) | 1
		}
		p := &Patch4{Slice4: Slice4{desc: []uint32{uint32(size)}, sparse: slices.Clone(raw)}}
		g := packFrames(p)
		q := &Octets4{p: p, mode: FrameFour, groups: g, records: size}
		if !slices.Equal(raw, readFrames(t, q)) || 4*len(p.sparse) != frameOptimum(raw) {
			t.Fatal(size, g)
		}
		if size >= 61 && (p.sparse[0]>>16)&15 != 15 {
			t.Fatal("full tag")
		}
	}
	for last := 5; last <= 4095; last++ {
		raw := []uint32{1, 1<<20 | 2, 2<<20 | 3, 3<<20 | 4, uint32(last)<<20 | 5}
		if (last <= 255) != (frameSavings(raw) == 1) {
			t.Fatal(last)
		}
	}
}

func TestFrameSegmentStorage(t *testing.T) {
	const m = 7
	rng := rand.New(rand.NewPCG(733, 905))
	for _, k := range []int{1, 7, 15, 65, 319, 512, 1535, 8191, 8192, 8193, 24576, 32767} {
		a := make([]int8, m*k)
		for i := range a {
			switch i / k {
			case 0:
				continue
			case 1:
				a[i] = -128
			default:
				if i/k == 2 && i%71 < 29 || rng.IntN(17) == 0 {
					a[i] = int8(rng.Uint32()) | 1
				}
			}
		}
		raw, err := PackOctets4(a, m, k, Words8)
		if err != nil {
			t.Fatal(err)
		}
		left, extra := raw.p.sparse, raw.p.outside
		best, sections, four := 0, 0, 0
		for _, d := range raw.p.desc {
			n, rest := nextCount(d, extra)
			if n > 0 {
				sections++
			}
			four += n / 4
			for j := 1; j < n; j++ {
				if left[j]>>20 <= left[j-1]>>20 {
					t.Fatal("unordered base input")
				}
			}
			best += frameOptimum(left[:n])
			left, extra = left[n:], rest
		}
		for _, mode := range []int{FrameFour, FrameEight} {
			q, err := PackOctets4(a, m, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			s, f, r, h := q.FrameCounts()
			if s != sections || f != four || 2*h > q.Groups() || r > q.Records()-4*q.Groups() ||
				q.Groups()-2*h > r || r+h > q.Groups() {
				t.Fatal("count invariant", s, f, r, h)
			}
			if q.Records() != raw.Records() || q.Bytes() != raw.Bytes()-4*q.Groups() ||
				q.WorkLen4() != raw.WorkLen4() || 4*len(q.p.sparse) != best ||
				!slices.Equal(raw.p.sparse, readFrames(t, q)) || !slices.Equal(raw.p.dense, q.p.dense) ||
				!slices.Equal(raw.p.desc, q.p.desc) || !slices.Equal(raw.p.outside, q.p.outside) {
				t.Fatal(k, mode)
			}
		}
	}
}

// Keep the original complete-array rewriter as a reference in tests.
func frameSavings(src []uint32) int {
	saved := 0
	for len(src) > 0 {
		g := frameGroups(src)
		saved += g
		src = src[1+4*g:]
	}
	return saved
}

func writeFrames(dst, src []uint32) int {
	n, _ := drainFrames(dst, src, 1)
	return n
}

func packFrames(p *Patch4) int {
	in, extra := p.sparse, p.outside
	saved := 0
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		saved += frameSavings(in[:n])
		in, extra = in[n:], rest
	}
	if len(in)+len(extra) != 0 {
		panic("blockdot: frame count")
	}
	if saved == 0 {
		return 0
	} // all leaders, tags are already zero
	dst := make([]uint32, len(p.sparse)-saved)
	in, extra = p.sparse, p.outside
	at := 0
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		at += writeFrames(dst[at:], in[:n])
		in, extra = in[n:], rest
	}
	if at != len(dst) {
		panic("blockdot: frame size")
	}
	p.sparse = dst
	return saved
}
