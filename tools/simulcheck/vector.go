//go:build goexperiment.simd

package main

import (
	"simd"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { vectorMethods = makeVectorMethods }

// One accumulator per lane. An OR over all coordinates retains any
// suspect bit. The high matrix can be replaced with one SGEMM if needed.
func flagged(acc simd.Int32s, bit int32) bool {
	var lanes [16]int32
	acc.Store(lanes[:])
	var tail int32
	for _, v := range lanes[:acc.Len()] {
		tail |= v
	}
	return tail&bit != 0
}

// Near 1.5*2^40, successive float32 values are 2^17 apart.
// Adding a packed dot rounds to the high digit. Halfway cases can
// only occur inside the range covered by the alarm.
const highBias float32 = 1.5 * (1 << 40)

func makeVectorMethods(c layoutCase) []single.Method {
	a, b := c.inputs()
	return preparedVector(a, b, c.n)
}

func preparedVector(a *operand, b [benchpair.Changes]*operand, n int) []single.Method {
	var want [benchpair.Changes]answers
	for j := range b {
		want[j] = reference(a.raw, b[j].raw, n)
	}
	plans := shiftPlans(a, b, n)
	tmp := make([]float32, n*n)
	r := verified{y: outputs(n), want: &want}
	one := func(j, h int) {
		single.SGEMM(tmp, a.fp[h], b[j].fp[h], n, n, n, n)
		vectorInts(r.y[h], tmp)
	}
	r.add("dense", func(j int) {
		for h := range count {
			one(j, h)
		}
	})
	r.add("shift", func(j int) {
		for h := range plans[j] {
			p := &plans[j][h]
			if p.route == ordinary {
				one(j, 2*h)
				one(j, 2*h+1)
				continue
			}
			single.SGEMM(tmp, p.left, p.right, n, n, n, n)
			if vectorRead(r.y[2*h], r.y[2*h+1], tmp) && p.route == checked {
				one(j, 2*h+1)
			}
		}
	})
	fp := floatOutput("shiftfp", n, want, func(j int, dst *[count][]float32) {
		for h := range plans[j] {
			p := &plans[j][h]
			i := 2 * h
			if p.route == ordinary {
				single.SGEMM(dst[i], a.fp[i], b[j].fp[i], n, n, n, n)
			} else {
				single.SGEMM(tmp, p.left, p.right, n, n, n, n)
				if !vectorReadFloat(dst[i], dst[i+1], tmp) || p.route == direct {
					continue
				}
			}
			single.SGEMM(dst[i+1], a.fp[i+1], b[j].fp[i+1], n, n, n, n)
		}
	})
	return append(r.out, nativeOutput(n, a, b, want), fp)
}
