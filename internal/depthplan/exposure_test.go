package depthplan

import (
	"math/big"
	"math/bits"
	"testing"
)

// Build the tail count at every integer threshold independently of
// the sweep. Use no logarithms or rounding except the documented
// per-level downward step in the implementation comparison.
func exposureHistogram(t *testing.T, s Shape, wide, rounded bool, threshold int) *big.Rat {
	m, k, w := s.Rows, s.Inner, s.Cols
	f := s.Words
	var best *big.Rat
	for e := 0; e <= min(m/2, k); e++ {
		last := m * k
		q := new(big.Rat)
		for j := 1; j <= m+max(threshold, e); j++ {
			var remaining int
			switch {
			case j <= m:
				y := min(j/2, e)
				remaining = m*k - y*(j-y)
			default:
				p := max(0, e-(j-m))
				remaining = p * p
				if j-m < threshold {
					remaining = max(remaining, m*k-e*(m-e)-m*(j-m))
				}
			}
			weight := last - remaining
			if weight < 0 {
				t.Fatal("negative", s, j, e)
			}
			last = remaining
			if weight == 0 {
				continue
			}
			d := f - int64(w*j)
			price := func(den int64) *big.Rat {
				if !rounded {
					return big.NewRat(1, den)
				}
				scale := new(big.Int).Lsh(big.NewInt(1), 96)
				return new(big.Rat).SetFrac(new(big.Int).Quo(scale, big.NewInt(den)), scale)
			}
			g := price(d)
			if !wide {
				cap := new(big.Rat).Add(price(f-int64(m*w)), price(f))
				if g.Cmp(cap) > 0 {
					g = cap
				}
			}
			q.Add(q, g.Mul(g, big.NewRat(int64(weight), 1)))
		}
		if last != 0 {
			t.Fatal("unfinished histogram")
		}
		if best == nil || best.Cmp(q) > 0 {
			best = q
		}
	}
	return best
}

func TestExposureHistogram(t *testing.T) {
	for _, m := range []int{2, 3, 4, 5, 13, 28, 69, 80, 109} {
		for _, k := range []int{1, 7, 32, 111} {
			for _, w := range []int{1, 3, 6} {
				for _, extra := range []int{0, 1, m * w / 2} {
					s := Shape{Rows: m, Cols: w, Inner: k, Words: int64(2*m*w + extra)}
					for _, p := range []*ExpansionBounds{s.ExpansionBound(), s.DepthBound()} {
						if p.Wide.Cmp(p.Any) < 0 {
							t.Fatal(s, p)
						}
						for _, wide := range []bool{false, true} {
							x := p.Any
							if wide {
								x = p.Wide
							}
							if q := exposureHistogram(t, s, wide, true, p.Threshold); x.Cmp(q) != 0 {
								t.Fatal(s, wide, q, x)
							}
							if q := exposureHistogram(t, s, wide, false, p.Threshold); x.Cmp(q) > 0 {
								t.Fatal("upward round", s, wide, q, x)
							}
						}
					}
				}
			}
		}
	}
}

// Dense reference on subsets of all (row,depth,column) triples.
// No prefix, column order or band decomposition is assumed. A call
// can select any nonempty subset on each axis. Reconstruct live A
// and B directly from completed triples; start a C entry once.
func exhaustiveTriples(m, k, w int, wide bool) []int {
	type region struct{ task, a, b, c uint }
	axes := func(rows, terms, cols int) region {
		var r region
		for i := range m {
			for j := range k {
				for l := range w {
					if (rows>>i)&(terms>>j)&(cols>>l)&1 == 0 {
						continue
					}
					r.task |= 1 << ((i*k+j)*w + l)
					r.a |= 1 << (i*k + j)
					r.b |= 1 << (j*w + l)
					r.c |= 1 << (i*w + l)
				}
			}
		}
		return r
	}
	var calls []region
	for x := 1; x < 1<<m; x++ {
		for y := 1; y < 1<<k; y++ {
			for z := 1; z < 1<<w; z++ {
				if wide && z != (1<<w)-1 {
					continue
				}
				calls = append(calls, axes(x, y, z))
			}
		}
	}
	n := m * k * w
	state := make([]region, 1<<n)
	for mask := 1; mask < len(state); mask++ {
		i := bits.TrailingZeros(uint(mask))
		r := state[mask&(mask-1)]
		r.a |= 1 << (i / w)
		r.b |= 1 << (i % (k * w))
		r.c |= 1 << ((i/(k*w))*w + i%w)
		state[mask] = r
	}
	// DP value is minimum peak capacity over covers in <= c calls.
	inf := m*k + k*w + m*w + 1
	step := make([]int, len(state))
	for i := 1; i < len(step); i++ {
		step[i] = inf
	}
	var optimum []int
	for range n {
		next := append([]int(nil), step...)
		for mask, peak := range step {
			if peak == inf {
				continue
			}
			live, open := state[mask], state[len(state)-1-mask]
			live.a &= open.a
			live.b &= open.b
			for _, r := range calls {
				if uint(mask)&r.task != 0 {
					continue
				}
				need := bits.OnesCount(live.a|r.a) + bits.OnesCount(live.b|r.b) + bits.OnesCount(live.c|r.c)
				idx := mask | int(r.task)
				next[idx] = min(next[idx], max(need, peak))
			}
		}
		step = next
		optimum = append(optimum, step[len(state)-1])
	}
	return optimum
}

func TestExposureTriples(t *testing.T) {
	cases := 0
	for m := 2; m <= 6; m++ {
		for k := 1; k <= 7; k++ {
			for w := 1; w <= 4; w++ {
				if m*k*w > 13 {
					continue
				}
				for _, wide := range []bool{false, true} {
					peaks := exhaustiveTriples(m, k, w, wide)
					for words := 2 * m * w; words <= m*k+k*w+m*w; words++ {
						calls := 0
						for i, z := range peaks {
							if z <= words {
								calls = i + 1
								break
							}
						}
						if calls == 0 {
							continue
						}
						s := Shape{Rows: m, Inner: k, Cols: w, Words: int64(words)}
						b := s.DepthBound()
						base := s.ExpansionBound()
						if b.Any.Cmp(base.Any) < 0 || b.Wide.Cmp(base.Wide) < 0 {
							t.Fatal("weaker", s, b, base)
						}
						lower := b.Any
						if wide {
							lower = b.Wide
						}
						if lower.Cmp(big.NewRat(int64(calls), 1)) > 0 {
							t.Fatal(s, wide, calls, lower)
						}
						cases++
					}
				}
			}
		}
	}
	t.Log("capacity comparisons against arbitrary rectangles", cases)
}

func TestExposureCounts(t *testing.T) {
	want := []int{10, 12, 13, 14, 6, 235, 30}
	for i, s := range []Shape{{5120, 96, 1536, 1228800}, {5120, 96, 1792, 1228800}, {5120, 96, 1920, 1228800}, {5120, 96, 2048, 1228800}, {1024, 128, 1024, 327680}, {4096, 8, 2048, 65536}, {8192, 64, 3072, 1310720}} {
		b := s.ExpansionBound()
		if b.Any.Cmp(big.NewRat(int64(want[i]-1), 1)) <= 0 || b.Wide.Cmp(big.NewRat(int64(want[i]), 1)) > 0 || b.Wide.Cmp(b.Any) != 0 {
			t.Fatal(s, b)
		}
		t.Log(s, b.Any.FloatString(8), b.Wide.FloatString(8), b.WideAt)
	}
}
