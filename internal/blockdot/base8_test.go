//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// A suffix search with independent tests of all individual fields.
func bestOctets(in []uint32) int {
	best := make([]int, len(in)+1)
	for i := len(in) - 8; i >= 0; i-- {
		best[i] = best[i+1]
		ok := true
		for j, limit := range []uint32{63, 127, 127, 255, 255, 255, 255} {
			if in[i+j+1]>>20-in[i]>>20 > limit {
				ok = false
			}
		}
		if ok {
			best[i] = max(best[i], 1+best[i+8])
		}
	}
	return best[0]
}

func TestBase8Greedy(t *testing.T) {
	var mask slotMask
	var in [16]uint32
	for _, spacing := range [][16]int{
		{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 198, 199, 200},
		{2, 65, 66, 129, 130, 131, 132, 257, 258, 320, 321, 384, 385, 448, 449, 512},
		{0, 64, 65, 128, 129, 191, 192, 256, 319, 320, 327, 444, 445, 450, 500, 4095},
	} {
		for bits := range 1 << 16 {
			clear(mask[:])
			n := 0
			for j, p := range spacing {
				if bits&(1<<j) != 0 {
					mask[p>>5] |= uint32(1) << uint(p&31)
					in[n] = uint32(p) << 20
					n++
				}
			}
			want := bestOctets(in[:n])
			tag, saved, g := baseLength(&mask, nil, sliceSlots, n)
			if g != want || saved != n/8+want || tag != uint32(want<<16|(n-8*want)) {
				t.Fatal(spacing, bits, n, g, want, tag, saved)
			}
		}
	}
}

func takeBase8(t *testing.T, in []uint32, c, n int, small bool) ([]uint32, []uint32) {
	var out []uint32
	for i := 0; i < c+n/8; i++ {
		relative := small && i < c
		next := 7
		if relative {
			next = 6
		}
		var base uint32
		for j := range 8 {
			offset, width := 12*j, 12
			if relative {
				offset = [8]int{0, 26, 19, 12, 32, 40, 48, 56}[j]
				width = [8]int{12, 6, 7, 7, 8, 8, 8, 8}[j]
			}
			var p uint32
			for bit := range width {
				x := offset + bit
				p |= (in[4+x/32] >> uint(x%32) & 1) << uint(bit)
			}
			if relative {
				if j == 0 {
					base = p
				} else {
					p += base
				}
			}
			if p >= 4096 {
				t.Fatal("position overflow")
			}
			coeff := (in[j/2] >> uint((j&1)*16)) & 65535
			out = append(out, p<<20|coeff)
		}
		in = in[next:]
	}
	return append(out, in[:n%8]...), in[n%8:]
}

func TestBase8Bytes(t *testing.T) {
	rng := rand.New(rand.NewPCG(6622, 509))
	for _, k := range []int{1, 15, 16, 17, 191, 383, 384, 385, 1536, 8191, 8192, 8193, 16413, 32768} {
		for shift := range 4 {
			const m = 12
			raw := make([]int8, m*k+shift)
			a := raw[shift:]
			for i := range a {
				r, j := i/k, i%k
				if r == 0 || r == 1 && j%70 > 0 || r > 2 && rng.IntN(1<<(r-3)) != 0 && !(r == 7 && j%1024 < 64) {
					continue
				}
				a[i] = int8(rng.Uint32()) | 1
			}
			p, err := PackChain4(a, m, k, false, false)
			if err != nil {
				t.Fatal(err)
			}
			var order []uint32
			for _, mode := range []int{Split12, Base8} {
				q, err := PackOctets4(a, m, k, mode)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(q.p.dense, p.dense) || len(q.p.desc) != len(p.desc) || len(q.p.outside) != len(p.outside) {
					t.Fatal("dense geometry", mode, k)
				}
				orig, extra, in, ext := p.sparse, p.outside, q.p.sparse, q.p.outside
				compressed, octets, sections, quartets := 0, 0, 0, 0
				var current []uint32
				for h, d := range p.desc {
					n, rest := nextCount(d, extra)
					tag, remain := nextCount(q.p.desc[h], ext)
					if n != 0 {
						sections++
						quartets += n / 4
					}
					if d&denseFlag != 0 {
						start := 0
						if d&mixedFlag != 0 {
							start = 1
						}
						if q.p.desc[h] != d || !slices.Equal(extra[start:len(extra)-len(rest)], ext[start:len(ext)-len(remain)]) {
							t.Fatal("changed dense continuation", h, mode, k)
						}
					}
					extra, ext = rest, remain
					c, loose := tag>>16, tag&65535
					if c*8+loose != n || c != bestOctets(orig[:n]) {
						t.Fatal(k, h, c, loose, n)
					}
					values, tail := takeBase8(t, in, c, loose, mode == Base8)
					in = tail
					current = append(current, values...)
					slices.Sort(values)
					if !slices.Equal(values, orig[:n]) {
						t.Fatal("changed indices or coefficients", mode, k, h)
					}
					compressed += c
					octets += n / 8
					orig = orig[n:]
				}
				if mode == Split12 {
					order = current
				} else if !slices.Equal(current, order) {
					t.Fatal("absolute control changed order")
				}
				s, g, active, doubles := q.FrameCounts()
				if s != sections || g != quartets || active != 0 || doubles != 0 {
					t.Fatal("absolute counts for split data", mode, k)
				}
				if ns, ng, _, _ := q.OctetCounts(); ns != sections || ng != octets {
					t.Fatal("octet metadata", mode, k)
				}
				want := p.Bytes() - 4*octets
				if mode == Base8 {
					want -= 4 * compressed
				}
				if len(in)+len(ext)+len(orig)+len(extra) != 0 || q.Bytes() != want || q.Records() != len(p.sparse) || q.Groups() != compressed || cap(q.p.sparse) != len(q.p.sparse) {
					t.Fatal("wrong allocation", mode, k, want, q.Bytes())
				}
			}
		}
	}
}
