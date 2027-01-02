package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestRecenterRange(t *testing.T) {
	if reCount(prefixMax) != 32 {
		t.Fatal("step bound")
	}
	for d := 0; d <= rePart; d++ {
		for _, wide := range []bool{false, true} {
			first, next := reRule(d, true, wide, false), reRule(d, false, wide, false)
			previous := prefixRule{half: reFixed}
			if wide {
				previous.half = reWide
			}
			if d > first.limit(prefixRule{}) || d > next.limit(previous) || first.half > previous.half || next.half > previous.half {
				t.Fatal(d, wide, first, next)
			}
		}
	}
	// A radius of 513 permits the endpoint x=512, then +1024
	// would admit a false candidate of -512 at the next step.
	v := prefixRule{half: 513}
	if !v.accepts(twistCode{512, 0}) || !v.accepts(twistCode{1536, 0}) || rePart <= v.limit(v) {
		t.Fatal("sharp half")
	}
}

// Repeated maximal shifts change neither byte next to the active one.
// In particular a sticky error cannot vanish on later negative shifts.
func TestRecenterCorrections(t *testing.T) {
	const top = 1<<24 - 1
	rule := reRule(1024, false, false, false)
	for _, x := range []int32{-top, -reHalf, reHalf, top} {
		for _, y := range []int32{-top, -reHalf, reHalf, top} {
			for _, damaged := range []bool{true, false} {
				tag := uint16(reInit)
				if damaged {
					tag |= reBad
				}
				for i := 1; i <= 31; i++ {
					z, next := reStep(twistCode{x, y}, tag, true, rule)
					tag = next
					if (tag&reBad != 0) != damaged {
						t.Fatal("lost flag", x, y, i, tag)
					}
					for j, v := range z {
						a := int32(tag>>(8*j)&127) - reBias
						value := ([2]int32{x, y})[j]
						if a < -62 || a > 62 || v < -reHalf || v >= reHalf || value != v+(a/int32(i)<<reShift) || a%int32(i) != 0 {
							t.Fatal(x, y, i, j, v, a)
						}
					}
				}
				end := reFinal(twistCode{x, y}, tag, true, rule)
				if (end[0] < 0) != damaged {
					t.Fatal("final flag", tag, end)
				}
				if !damaged {
					dx, dy := (x+reHalf)>>reShift, (y+reHalf)>>reShift
					if end != (prefixState{prefixOffset + x + (31 * dx << reShift), y + (31 * dy << reShift)}) {
						t.Fatal(end)
					}
				}
			}
		}
	}
	_, tag := reStep(twistCode{0, 0}, reInit, false, rule)
	if tag&reBad == 0 {
		t.Fatal("infinite not retained")
	}
}

func TestRecenterPairLimits(t *testing.T) {
	const d = rePairDepth
	for _, sign := range []int{-1, 1} {
		if reMarker+float32(sign*4097*d) != reMarker {
			t.Fatal("marker lost")
		}
		for _, x := range []int{-1024, -1, 0, 1023} {
			z := float32(x + 4096*sign*100)
			a, b, ok := rePairCheck(z, d)
			if !ok || a != x || b != sign*100 {
				t.Fatal(x, a, b)
			}
		}
	}
	for _, z := range []float32{1024, -1025, reMarker, float32(math.Inf(1)), float32(math.NaN()), 4096 * 2048} {
		if _, _, ok := rePairCheck(z, d); ok {
			t.Fatal(z)
		}
	}
	if _, _, ok := rePairCheck(4096*2048, 0); !ok {
		t.Fatal("overly strict final test")
	}
}

func TestRecenterBitReference(t *testing.T) {
	for _, d := range []int{1, 64, 127, 129, 2049, 32768} {
		c := rectCase{"bit", 3, d, 17, 608}
		r := drawReProduct(c)
		ref := drawTritProduct(c, prefixMax)
		for j, v := range r.want {
			for i, x := range v {
				if x != ref.want[j][i] {
					t.Fatal(d, j, i, x, ref.want[j][i])
				}
			}
		}
	}
}

func TestRecenterCompressedRepair(t *testing.T) {
	rng := rand.New(rand.NewPCG(60840, 29))
	for _, k := range []int{1, 17, 3073, 32768} {
		r := drawReProduct(rectCase{"repair", 5, k, 30, rng.Uint64()})
		p := r.rePlan()
		for j, b := range r.b {
			pair := storeColumns(b, k, r.n)
			for row := range r.m {
				out := r.want[j][row*r.n:][:r.n]
				for col := range p.h {
					x := reRepair(p.repair, p.left, row*k, k, p.right[j], p.h, col)
					for d, y := range x {
						if int(out[d*p.h+col]) != y {
							t.Fatal(k, j, row, col, d, y)
						}
					}
				}
				for col := range r.n / 2 {
					x, y := rePairRepair(p.left, row*k, k, pair, r.n/2, col)
					if int(out[col]) != x || int(out[r.n/2+col]) != y {
						t.Fatal("pair", k, j, row, col, x, y)
					}
				}
			}
		}
	}
}
