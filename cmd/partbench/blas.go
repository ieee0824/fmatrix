package main

import (
	"fmatrix/internal/single"
	"math"
)

// The strongest dense control stores the original BF16 samples and
// input bytes exactly as FP32 before timing, with no extra packing.
func (p *trial) blas() {
	if single.BLASSequence == nil {
		panic("blas requires Accelerate")
	}
	x := make([]float32, len(p.x))
	for i, v := range p.x {
		x[i] = float32(v)
	}
	var maxAbs, maxScaled float64
	nu := float64(2*p.k+2) / (1 << 24)
	check := func(q int) {
		for i, v := range p.dst {
			delta := math.Abs(p.raw[q*p.m+i] - float64(v))
			var bound float64
			for j, a := range p.w[i*p.k : i*p.k+p.k] {
				bound += math.Abs(float64(a) * float64(p.x[q*p.k+j]))
			}
			if !(delta <= bound*nu/(1-nu)) {
				panic("dense reference beyond rounding envelope")
			}
			maxAbs = max(maxAbs, delta)
			if bound != 0 {
				maxScaled = max(maxScaled, delta/bound)
			}
		}
	}
	for q := range p.count {
		for j := range p.dst {
			p.dst[j] = float32(math.NaN())
		}
		single.BLASBatch(p.dst, p.w, x[q*p.k:q*p.k+p.k], p.m, p.k, 1, p.k, true)(1)
		check(q)
	}
	f := single.BLASSequence(p.dst, p.w, x, p.m, p.k, 1, p.k, true, p.count)
	f(2)
	check(p.count - 1)
	p.methods = append(p.methods, single.Method{Name: "blas", Run: func() { f(1) }, Batch: f})
	p.info["blas"] = metadata{bytes: 4 * int64(p.m*p.k), maxAbs: maxAbs, maxScaled: maxScaled}
}
