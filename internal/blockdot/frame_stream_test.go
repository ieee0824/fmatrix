//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/rowspan"
)

func TestCountFrameMasks(t *testing.T) {
	// The same sparse locations with dense intervals punched out must
	// form the same groups, including those spanning both sides of a gap.
	rng := rand.New(rand.NewPCG(35239, 32))
	var mask slotMask
	for trial := range 4096 {
		width := 2 + 2*rng.IntN(sliceSlots/2)
		density := 1 << uint(trial%12)
		clear(mask[:])
		for i := range width {
			if rng.IntN(density) == 0 {
				mask[i/32] |= uint32(1) << uint(i&31)
			}
		}
		var runs []rowspan.Run
		for i := 0; i < width; {
			i += rng.IntN(153)
			if i >= width {
				break
			}
			end := min(width, i+1+rng.IntN(93))
			runs = append(runs, rowspan.Run{Start: i, End: end})
			i = end
		}
		changed := mask
		for _, v := range runs {
			for i := v.Start; i < v.End; i++ {
				changed[i/32] &= ^(uint32(1) << uint(i&31))
			}
		}
		var raw []uint32
		for i := range width {
			if changed[i/32]>>uint(i&31)&1 != 0 {
				raw = append(raw, uint32(i)<<20|1)
			}
		}
		saved := countFrameGroups(&mask, runs, width)
		if 4*(len(raw)-saved) != frameOptimum(raw) {
			t.Fatal("wrong frame count", trial, len(raw), width, saved)
		}
	}
}

func TestFrameStreaming(t *testing.T) {
	rng := rand.New(rand.NewPCG(194, 1337))
	const m = 8
	for _, k := range []int{1, 2, 3, 7, 31, 191, 192, 193, 383, 384, 385, 4096, 8191, 8192, 8193, 16411, 24576, 32767} {
		for shift := range 4 {
			src := make([]int8, m*k+shift)
			a := src[shift:]
			for i := range a {
				row, j := i/k, i%k
				if row == 0 || row == 1 && j%253 != 0 {
					continue
				}
				if row == 2 || row == 3 && j%181 < 33 || rng.IntN(3+row) == 0 {
					a[i] = int8(rng.Uint32()) | 1
				}
			}
			q, err := PackOctets4(a, m, k, FrameEight)
			if err != nil {
				t.Fatal(err)
			}
			prior, err := PackChain4(a, m, k, false, false)
			if err != nil {
				t.Fatal(err)
			}
			records := len(prior.sparse)
			groups := packFrames(prior)
			if q.Groups() != groups || q.Records() != records || q.Bytes() != prior.Bytes() ||
				!slices.Equal(q.p.sparse, prior.sparse) || !slices.Equal(q.p.outside, prior.outside) ||
				!slices.Equal(q.p.dense, prior.dense) || !slices.Equal(q.p.desc, prior.desc) {
				t.Fatal(k, shift)
			}
			if cap(q.p.sparse) != len(prior.sparse) {
				t.Fatal("spare backing array")
			}
		}
	}
}

func TestFrameDrainBound(t *testing.T) {
	var a [2 * sliceSlots]int8
	var words [sliceSlots]uint32
	for i := range a {
		a[i] = int8(1 + i%127)
	}
	// Force the maximum possible input per append regardless of what
	// the actual density-based planner would have decided.
	for _, chunk := range []int{2, 60, 62, 64, 128, 192, 194, 256, 258, 4096} {
		var dst [sliceSlots]uint32
		buf := frameBuffer{out: dst[:]}
		for first := 0; first < sliceSlots; first += chunk {
			buf.gap(a[:], first, min(first+chunk, sliceSlots))
			if buf.used > 252 {
				t.Fatal("pending bound", buf.used)
			}
		}
		buf.drain(1)
		var encoded [sliceSlots]uint32
		n := scalarNaturalEmit(words[:], a[:])
		length := writeFrames(encoded[:], words[:n])
		if buf.used != 0 || len(buf.out) != len(dst)-length || !slices.Equal(dst[:length], encoded[:length]) {
			t.Fatal("chunk affected output", chunk)
		}
	}
}
