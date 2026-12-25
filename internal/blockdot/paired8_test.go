//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestPaired8Layout(t *testing.T) {
	// Independently decode the bytes and bits, including both sides
	// of every field boundary and positions near the end of a segment.
	for _, u := range []uint32{0, 37, 3840} {
		for step := range uint32(256) {
			var record [8]uint32
			for i, d := range []uint32{0, 1 + step%63, 64 + step%31, 95 + step%33, 128 + step%32, 160 + step%32, 192 + step%32, 224 + step%32} {
				record[i] = (u+d)<<20 | (step+uint32(491*i))&65535
			}
			var out [7]uint32
			out[6] = 0x5e743896
			if n := len(putShort(out[:], record[:], RightPaired8)); n != 1 || out[6] != 0x5e743896 {
				t.Fatal("short group overrun")
			}
			for j, w := range record {
				pos := out[0] >> 20
				if j > 0 {
					word := 0
					if j >= 4 {
						word = 5
					}
					offset := [8]uint{20, 14, 0, 7, 0, 8, 16, 24}[j]
					pos += (out[word] >> offset) & rightLimits[j]
				}
				coeff := out[1+j/2] >> uint(8*(j%2))
				got := pos<<20 | coeff&255 | (coeff>>16&255)<<8
				if got != w {
					t.Fatalf("slot %d %x != %x", j, got, w)
				}
			}
		}
	}
}

func TestPaired8Counts(t *testing.T) {
	for _, k := range []int{512, 8192, 8192 + 511, 16384} {
		for _, modes := range [][2]int{{Base8, Paired8}, {Right8, RightPaired8}} {
			for _, tail := range []int{0, 8, 13, 17} {
				a := pairsOfOctets(k, 2, tail)
				x, err := PackOctets4(a, 64, k, modes[0])
				if err != nil {
					t.Fatal(err)
				}
				y, err := PackOctets4(a, 64, k, modes[1])
				if err != nil {
					t.Fatal(err)
				}
				if x.Bytes() != y.Bytes() || x.Groups() != y.Groups() || x.Records() != y.Records() ||
					!slices.Equal(x.p.desc, y.p.desc) || !slices.Equal(x.p.outside, y.p.outside) ||
					!slices.Equal(x.p.dense, y.p.dense) {
					t.Fatal(modes, k, tail)
				}
				// Compare the complete suffix of each segment, including
				// the ordinary tail, rather than just the total length.
				xs, ys, ex := x.p.sparse, y.p.sparse, x.p.outside
				for _, d := range x.p.desc {
					count, next := nextCount(d, ex)
					ex = next
					n, rest := 6*(count>>16), count&65535
					end := n + rest - rest/8
					if !slices.Equal(xs[n:end], ys[n:end]) {
						t.Fatal("suffix changed")
					}
					xs, ys = xs[end:], ys[end:]
				}
			}
		}
	}
}
