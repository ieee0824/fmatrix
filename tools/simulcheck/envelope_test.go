package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Count the joint event by enumerating complete ternary columns.
// Shared entries across the three rows make the events dependent.
func TestEnvelopeProbability(t *testing.T) {
	g := rand.New(rand.NewPCG(113811, 56122))
	for k := 1; k <= 8; k++ {
		size := 1
		for range k {
			size *= 3
		}
		for trial := range 22 {
			a := make([]int, 3*k)
			m := &overlapMasks{weight: make([]int, 3)}
			for i := range a {
				a[i] = g.IntN(3) - 1
				if trial%3 == 0 {
					a[i] = a[i%k]
				}
				if trial%3 == 1 && i >= k {
					a[i] = -a[i%k]
				}
				m.weight[i/k] += oddAbs(a[i])
			}
			for cap := 0; cap <= k; cap++ {
				hit := 0
				var count [3]int
				for j := range size {
					v := j
					var x [3]int
					for i := range k {
						d := v%3 - 1
						v /= 3
						for row := range x {
							x[row] += a[row*k+i] * d
						}
					}
					outside := false
					for i, s := range x {
						if oddAbs(s) > cap {
							outside = true
							count[i]++
						}
					}
					if outside {
						hit++
					}
				}
				p := envelopePlan{masks: m, n: 1537, groups: []envelopeRow{{full: cap, marginTriple: marginTriple{row: [3]int{0, 1, 2}}}}}
				p.chooseSpans(k)
				e := p.groups[0]
				f := func(x int) float64 { return float64(x) / float64(size) }
				if math.Abs(e.lower-f(max(count[0], count[1], count[2]))) > 1e-13 ||
					math.Abs(e.upper-min(1, f(count[0]+count[1]+count[2]))) > 1e-13 ||
					f(hit) < e.lower-1e-13 || f(hit) > e.upper+1e-13 {
					t.Fatal(k, trial, cap, e, count, hit)
				}
				cost := func(w int) float64 { return 4*float64((p.n+w-1)/w) + envelopeExpected(f(hit), w, p.n) }
				for _, width := range []int{64, 128, 256, 512, 1024, p.n} {
					if cost(e.span) > math.Sqrt(3)*cost(width)+1e-10 {
						t.Fatal(k, trial, cap, f(hit), e.span, width)
					}
				}
			}
		}
	}
}

func TestEnvelopeGate(t *testing.T) {
	const bias = float32(1.5 * (1 << 23))
	for b := 129; b <= 511; b += 2 {
		for c := 129; c <= 511; c += 2 {
			v := marginTriple{radix: oddRadix{b, c}}
			_, limit := envelopeBounds(v)
			boundary := (limit + 1) * b * c
			if boundary > (1<<24)-512 {
				t.Fatal(b, c, limit)
			}
			inv := 1 / float32(b*c)
			for _, sign := range []int{-1, 1} {
				x := float32(sign * boundary)
				q := int(float32(float32(x*inv)+bias) - bias)
				fused := int(float32(float64(x)*float64(inv)+float64(bias)) - bias)
				if q != sign*(limit+1) || fused != q {
					t.Fatal(b, c, sign, q, fused, limit)
				}
			}
		}
	}
}
