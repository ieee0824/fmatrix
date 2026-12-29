package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestPrunedPrograms(t *testing.T) {
	checkPairPrograms(t, PrunedPairs, 3, 2)
	rng := rand.New(rand.NewPCG(239, 53))
	for _, c := range []struct {
		k, r int
		q    int64
	}{{4, 2, 2}, {7, 3, 2}, {6, 3, 3}, {8, 4, 2}} {
		a, x, y := plantedLayer(rng, c.k, c.r, c.q, 0, 0)
		p, err := CompileJohnsonMethod(a, len(x), len(y), PrunedPairs)
		if c.k != 8 {
			if err != ErrLayerMethod {
				t.Fatal(c, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := CompileJohnsonMethod(a, len(x), len(y), ComplementPairs)
		s := p.Stats()
		if s.Additions != 596 || s.Multiplies != 74+140 || p.RetainedBytes() != b.RetainedBytes() || p.WorkLen() != b.WorkLen() {
			t.Fatal(c, s)
		}
	}
}

// Count the actual skipped forward and reverse assignments at the
// group boundaries independently of the cost formula in pairStats.
func TestPrunedRuns(t *testing.T) {
	for q := 2; q <= 8; q++ {
		h := 2*q + 1
		n := 1
		for i := 1; i <= q; i++ {
			n = n * (h + 1 - i) / i
		}
		b, ok := combinations(h, q, n)
		if !ok {
			t.Fatal(q)
		}
		f := b.inclusion()
		ends := make([]int, q+2)
		f.boundaries(ends)
		lo, next, down, up := 0, 0, 0, 0
		c := b.at(h, q-1)
		for _, hi := range ends {
			first, count := f.block(lo, hi)
			if first != next || count > c {
				t.Fatal(q, lo, hi, first, count, c)
			}
			next += count
			for j := lo; j < hi-1; j++ {
				v := f.runs[j]
				if v.src >= 0 {
					down += v.n
					if v.dst < 0 {
						down--
					}
				}
				if lo == 0 || j != hi-2 {
					up += v.n
				}
			}
			lo = hi
		}
		low := f.size - n
		if next != n || lo != len(f.runs) || down != (h-q)*low-n+1 || up != (h-q+1)*low-n+1-c {
			t.Fatal(q, n, next, down, up)
		}
	}
}
