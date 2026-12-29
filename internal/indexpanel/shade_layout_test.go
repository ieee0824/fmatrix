//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent loss computed by sorting all lines in every set.
func shadeLoss(w *shadeWeights, h int) uint32 {
	var cost uint32
	for s := range 128 {
		var group [len(shadeWeights{}) / 128]uint32
		for i := range group {
			group[i] = w[s+i*128]
		}
		slices.Sort(group[:])
		for _, f := range group[:len(group)-h] {
			cost += f
		}
	}
	return cost
}

func TestShadeRange(t *testing.T) {
	for phase := range 4 {
		for off := range 256 {
			for q := 1; q+off <= 256; q++ {
				b := shadeRange(phase, off, q)
				if b.size > 64 || (b.id+phase)%4 != 0 || b.first*4 != b.id+phase {
					t.Fatal("origin", b)
				}
				var labels [256]byte
				var slots [64]byte
				for j := range labels {
					labels[j] = byte(j)
				}
				for j := range b.size {
					slots[j] = byte(b.size - 1 - j)
				}
				b.compose(&labels, &slots)
				var seen [256]bool
				for i, j := range labels {
					first := ((phase+i)/4)*4 - phase
					whole := first >= off && first+4 <= off+q
					inside := i >= b.id && i < b.id+4*b.size
					if seen[j] || inside != whole || (!whole && int(j) != i) || (i-int(j))%4 != 0 {
						t.Fatal("fragment", phase, off, q, i, j, b)
					}
					seen[j] = true
				}
			}
		}
	}
}

func TestShadeAssign(t *testing.T) {
	rng := rand.New(rand.NewPCG(76, 4))
	for trial := range 1500 {
		var before shadeWeights
		for i := range before {
			before[i] = []uint32{0, 1, 100, 256, 65535, uint32(rng.IntN(65537))}[rng.IntN(6)]
		}
		n := rng.IntN(65)
		start := rng.IntN(len(before) - n + 1)
		block := shadeBlock{start, n, 0}
		h := 1 + trial%4
		w := before
		var labels [64]byte
		saved := w.assign(&labels, block, h)
		orig, now := shadeLoss(&before, h), shadeLoss(&w, h)
		if now > orig || orig-now != saved || saved == 0 && w != before {
			t.Fatal("loss", trial, orig, now, saved)
		}
		var seen [64]bool
		verify := before
		for i := range n {
			slot := int(labels[i])
			if slot >= n || seen[slot] || saved == 0 && slot != i {
				t.Fatal("permutation", trial, i, slot)
			}
			seen[slot] = true
			verify[start+slot] = before[start+i]
		}
		if verify != w {
			t.Fatal("placement", trial)
		}
	}
}

// Enumerate all placements for small complete blocks using only the
// cost of the affected sets. Never use the h-th order statistic.
func TestShadeBrute(t *testing.T) {
	rng := rand.New(rand.NewPCG(76, 1024))
	for h := 1; h <= 4; h++ {
		for trial := range 80 {
			var w shadeWeights
			n := 1 + trial%8
			b := shadeBlock{123, n, 0} // straddle the last set
			for j := range w {
				w[j] = uint32(rng.IntN(17))
			}
			var cost [8][8]uint32
			for dst := range n {
				line := b.first + dst
				for src := range n {
					var freqs []uint32
					for j := line % 128; j < len(w); j += 128 {
						if j != line {
							freqs = append(freqs, w[j])
						}
					}
					freqs = append(freqs, w[b.first+src])
					slices.Sort(freqs)
					for _, k := range freqs[:len(freqs)-h] {
						cost[src][dst] += k
					}
				}
			}
			var permute func(int, int, uint32)
			best := ^uint32(0)
			permute = func(src, used int, total uint32) {
				if src == n {
					best = min(best, total)
					return
				}
				for dst := range n {
					if used&(1<<dst) == 0 {
						permute(src+1, used|1<<dst, total+cost[src][dst])
					}
				}
			}
			permute(0, 0, 0)
			var target [64]byte
			w.assign(&target, b, h)
			var got uint32
			for j := range n {
				got += cost[j][target[j]]
			}
			if got != best {
				t.Fatal(h, trial, got, best)
			}
		}
	}
}
