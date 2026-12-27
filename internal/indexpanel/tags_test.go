//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && tagsprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTagForest(t *testing.T) {
	// A full balanced tree uses all byte values, including 255.
	var f tagForest
	var x [256]peelMask
	for i := range f {
		f[i].parent = -1
		x[i] = peelMask{uint32(i) << 8, uint32(i) * 367, uint32(i * i), 0x80000000 ^ (uint32(i) << 20)}
	}
	for width := 1; width < 256; width *= 2 {
		for i := 0; i < 256; i += 2 * width {
			a, b := i+width-1, i+2*width-1
			if !f.link(a, b, anchorXor(x[a], x[b])) {
				t.Fatal("tree")
			}
		}
	}
	for j := range 5 {
		for i := 255; i >= 0; i-- {
			a, d := f.root(i)
			if anchorXor(x[i], x[a]) != d {
				t.Fatal("halving", i, j)
			}
			if !f.link(255-i, i, anchorXor(x[255-i], x[i])) {
				t.Fatal("cycle")
			}
		}
	}
	if f.link(19, 19, peelMask{0, 0, 0, 1 << 31}) {
		t.Fatal("high bit")
	}
}

func TestTagSmall(t *testing.T) {
	// Solve the original minimum directly, without using XOR constraints
	// or treating duplicate rows as different dictionary entries.
	rng := rand.New(rand.NewPCG(29, 67))
	accepted, declined := 0, 0
	for trial := range 1500 {
		var xs []uint64
		var common [3]uint64
		for i := range common {
			common[i] = 15
			for range 1 + rng.IntN(5) {
				x := rng.Uint64() & 15
				common[i] &= x
				xs = append(xs, x<<8|uint64(i))
			}
		}
		mutable := common[0] | common[1] | common[2]
		var used [16]bool
		needed := 0
		for _, x := range xs {
			u := (x >> 8) &^ mutable
			if !used[u] {
				used[u] = true
				needed++
			}
		}
		best := 17
		for a := common[0]; ; a = (a - 1) & common[0] {
			for b := common[1]; ; b = (b - 1) & common[1] {
				for c := common[2]; ; c = (c - 1) & common[2] {
					var dict [16]bool
					n := 0
					for _, x := range xs {
						y := (x >> 8) - [3]uint64{a, b, c}[x&255]
						if !dict[y] {
							dict[y] = true
							n++
						}
					}
					best = min(best, n)
					if c == 0 {
						break
					}
				}
				if b == 0 {
					break
				}
			}
			if a == 0 {
				break
			}
		}
		a := anchorRows(xs, 16)
		saved := slices.Clone(a)
		p, state, err := PackTags(a, len(xs), 16, false)
		if err != nil || (state == TagSolved || state == TagSingle) != (best == needed) {
			t.Fatal("tag decision", trial, xs, err, state, best, needed)
		}
		if state == TagUnknown {
			declined++
		} else {
			accepted++
		}
		if trial%100 == 0 {
			checkPeelPlan(t, a, len(xs), 16, p)
			other, again, err := PackTags(a, len(xs), 16, true)
			if err != nil || again != state {
				t.Fatal("fallback", again, state, err)
			}
			checkPeelPlan(t, a, len(xs), 16, other)
		}
		if !slices.Equal(a, saved) {
			t.Fatal("mutation")
		}
	}
	if accepted == 0 || declined == 0 {
		t.Fatal("missing branch")
	}
}

func TestTagLimits(t *testing.T) {
	if _, state, err := PackTags([]int8{0, 0, 0, 0, 0, 0, 0, 1}, 1, 8, true); err != nil || state != TagSingle {
		t.Fatal("single")
	}
	if _, _, err := PackTags([]int8{0, 0, 0, 0, 0, -1, 0, 1}, 1, 8, true); err != ErrShape {
		t.Fatal("binary check")
	}
	if _, _, err := PackTags(nil, 65537, 24, false); err != ErrShape {
		t.Fatal("limit")
	}
	// Two classes use all 256 mandatory tags. A third class keeps bit
	// 16 mutable while the first two disagree at just tag 0.
	for _, bad := range []bool{false, true} {
		var xs []uint64
		for i := range 3 {
			for y := range 256 {
				v := uint64(i + y*256)
				if i == 2 || bad && i == 1 && y == 0 {
					v |= 1 << 16
				}
				xs = append(xs, v)
			}
		}
		// Both owners are stationary on the perturbed input. It is
		// valid to reject on either the stationary or conflict bound.
		x := anchorRows(xs, 24)
		p, st, err := PackTags(x, len(xs), 24, false)
		if err != nil || !bad && st != TagSolved || bad && st != TagConflict && st != TagStationary {
			t.Fatal("boundary", bad, st, err)
		}
		checkPeelPlan(t, x, len(xs), 24, p)
	}
	xs := make([]uint64, 257)
	for i := range xs {
		xs[i] = uint64(i) << 8
	}
	if _, s, err := PackTags(anchorRows(xs, 24), 257, 24, false); s != TagOverflow || err != nil {
		t.Fatal(s, err)
	}
}
