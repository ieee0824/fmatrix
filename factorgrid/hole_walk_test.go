package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func holeReference(k, a int, d uint64, x []int64, up bool) []int64 {
	layer := bandOracleMasks(k, a, a)
	var keep []uint64
	for j := a; j >= 0; j-- {
		if d>>j&1 != 0 {
			keep = append(keep, bandOracleMasks(k, j, j)...)
		}
	}
	n := len(keep)
	if up {
		n = len(layer)
	}
	out := make([]int64, n)
	for i, u := range keep {
		for j, s := range layer {
			if u&^s == 0 {
				if up {
					out[j] += x[i]
				} else {
					out[i] += x[j]
				}
			}
		}
	}
	return out
}

func TestHoleWalk(t *testing.T) {
	rng := rand.New(rand.NewPCG(290, 789))
	runs, values := 0, 0
	for k := 2; k <= 11; k++ {
		for a := 1; a <= k/2; a++ {
			for mask := uint64(1); mask < uint64(2)<<a; mask++ {
				for _, mode := range []bool{false, true} {
					p, ok := planHoleLayout(k, a, mask, mode)
					if !ok {
						t.Fatal(k, a, mask)
					}
					v, w := make([]int64, p.n), make([]int64, p.work())
					for _, up := range []bool{true, false} {
						for i := range w {
							w[i] = int64(rng.Uint64())
						}
						for i := range v {
							v[i] = int64(rng.Uint64())
						}
						in, out := v, w[:p.values]
						end := p.n
						if up {
							in, out = out, in
							end = 0
						}
						old := slices.Clone(in)
						want := holeReference(k, a, mask, in, up)
						s := bandStream{data: v, width: 1}
						p.apply(&s, w, up)
						if !slices.Equal(out, want) || s.pos != end || (!up || mode) && !slices.Equal(in, old) {
							t.Fatal(k, a, mask, mode, up, s.pos, end)
						}
						runs++
						values += len(out)
					}
				}
			}
		}
	}
	t.Log("transforms", runs, "components", values)
}

// Simultaneously exercising long holes, multiple active gaps, a
// separate identity, and a nonzero lower endpoint. Use full bands
// to get a linear-space reference at this size.
func TestHoleWalkWide(t *testing.T) {
	const k, a = 18, 8
	rng := rand.New(rand.NewPCG(290, 18))
	full, _ := planBand(k, a, 0, a)
	x, w := make([]int64, full.order), make([]int64, full.work())
	for i := range x {
		x[i] = int64(rng.Uint64())
	}
	direct := bandStream{data: x, width: 1}
	full.apply(&direct, w, false)
	for _, d := range []uint64{1 | 1<<3 | 1<<7, 1<<1 | 1<<4 | 1<<7 | 1<<8, 1 | 1<<6, 1<<1 | 1<<7, 1<<2 | 1<<4 | 1<<6 | 1<<8} {
		p, _ := planHoleLayout(k, a, d, true)
		tmp, y := make([]int64, p.work()), make([]int64, p.n)
		target := bandStream{data: y, width: 1}
		if n := testing.AllocsPerRun(1, func() {
			p.apply(&direct, tmp, false)
			p.apply(&target, tmp, true)
		}); n != 0 {
			t.Fatal(n)
		}
		selectWork := slices.Clone(w)
		pos, used := 0, 0
		for j := a; j >= 0; j-- {
			m, _ := bandChoose(k, j)
			block := selectWork[pos : pos+m]
			if d>>j&1 == 0 {
				clear(block)
			} else {
				if !slices.Equal(tmp[used:used+m], block) {
					t.Fatal("gaps", d, j)
				}
				used += m
			}
			pos += m
		}
		want := make([]int64, p.n)
		io := bandStream{data: want, width: 1}
		full.apply(&io, selectWork, true)
		if used != p.values || !slices.Equal(y, want) {
			t.Fatal("transpose", d)
		}
	}
}
