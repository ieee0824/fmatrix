package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// The input seed is independent of the schedule seed. Seed zero is a
// deliberately adverse case in which every middle coefficient wraps.
type layoutCase struct {
	name string
	n    int
	seed uint64
}

var layoutCases = []layoutCase{
	{"six-96", 96, 553}, {"six-128", 128, 553},
	{"check1-96", 96, 1553}, {"check1-128", 128, 1553},
	{"check2-96", 96, 2553}, {"check2-128", 128, 2553},
	{"carry-128", 128, 0},
}

var rawCases = []layoutCase{
	{"six-96", 96, 553}, {"six-128", 128, 553},
	{"check3-96", 96, 3553}, {"check3-128", 128, 3553},
	{"check4-96", 96, 4553}, {"check4-128", 128, 4553},
	{"carry-128", 128, 0},
}

func (c layoutCase) inputs() (*operand, [benchpair.Changes]*operand) {
	if c.seed != 0 {
		return drawInputs(c.n, 0, c.seed)
	}
	// Every dot has 127 equal-sign summands and one zero. Alternating
	// row and column signs exercise both directions of carry.
	n := c.n
	stripes := func(right bool, batch int) *operand {
		var v six
		for h := range v {
			v[h] = make([]int8, n*n)
			for i := range n {
				for k := range n - 1 {
					at := i*n + k
					if right {
						at = k*n + i
					}
					v[h][at] = 1 - 2*int8((i+batch+h/2)%2)
				}
			}
		}
		return prepare(v, right, n)
	}
	var b [benchpair.Changes]*operand
	for j := range b {
		b[j] = stripes(true, j)
	}
	return stripes(false, 0), b
}

// A secondary time reference: return six independent native FP32
// outputs, with no conversion. This has a different output type.
func nativeOutput(n int, a *operand, b [benchpair.Changes]*operand, want [benchpair.Changes]answers) single.Method {
	return floatOutput("native", n, want, func(j int, out *[count][]float32) {
		for h := range out {
			single.SGEMM(out[h], a.fp[h], b[j].fp[h], n, n, n, n)
		}
	})
}

func floatOutput(name string, n int, want [benchpair.Changes]answers, run func(int, *[count][]float32)) single.Method {
	return verifyFloat(name, n*n, want, run)
}

func verifyFloat(name string, size int, want [benchpair.Changes]answers, run func(int, *[count][]float32)) single.Method {
	var out [count][]float32
	for h := range out {
		out[h] = make([]float32, size)
	}
	for j := range want {
		for h := range out {
			for i := range out[h] {
				out[h][i] = 9999
			}
		}
		run(j, &out)
		for h := range out {
			for i, v := range out[h] {
				if v != float32(want[j][h][i]) {
					panic(name + " SGEMM result")
				}
			}
		}
	}
	return single.Method{Name: name, Run: func() {
		for j := range want {
			run(j, &out)
		}
	}}
}
