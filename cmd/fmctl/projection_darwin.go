package main

import (
	fm "fmatrix"
	"fmt"
	"io"
	"math"
	"slices"
)

const mvStart = 90

var projections = []struct {
	name   string
	layout fm.ProjectionLayout
}{
	{"gemv8", fm.FP32x8}, {"gemv8-pld", fm.FP32x8}, {"gemv16", fm.FP32x16}, {"gemv8-scalar", fm.FP32x8},
	{"w8-scalar", fm.Q8Row}, {"w8-dual", fm.Q8Row}, {"w8-pair", fm.Q8Pair}, {"w8-pld", fm.Q8Pair},
	{"w4-scalar", fm.Q4Row}, {"w4-pair", fm.Q4Pair}, {"w4-pld", fm.Q4Pair}, {"w4g32", fm.Q4Pair32}, {"w8g32", fm.Q8Pair32},
	{"w8-a16", fm.Q8Pair}, {"w4-a16", fm.Q4Pair},
	{"w8-stream16", fm.Q8Pair}, {"w4-stream16", fm.Q4Pair}, {"w8-wide16", fm.Q8Pair},
	{"w8-stream", fm.Q8Pair}, {"w4-stream", fm.Q4Pair},
	{"w6-linear", fm.Q6Linear}, {"w6-scalar", fm.Q6Rotate}, {"w6-direct", fm.Q6Rotate}, {"w6-pld", fm.Q6Rotate}, {"w6-twice", fm.Q6Rotate},
	{"w6-literal", fm.Q6Literal}, {"w6-paired", fm.Q6RotatePair}, {"w6-literal-pair", fm.Q6LiteralPair}, {"w4-line16", fm.Q4Pair},
}

// Operation 110 is the independent W2 request, never a projection.
func projectionCode(index int) uint32 {
	id := uint32(mvStart + index)
	if id >= 110 {
		id++
	}
	return id
}
func projectionIndex(id uint32) int {
	if id > 110 {
		id--
	}
	return int(id) - mvStart
}
func init() {
	for j, desc := range projections {
		modes[desc.name] = projectionCode(j)
		benchNames = append(benchNames, desc.name)
	}
}
func projectionMode(id uint32) bool {
	return id >= mvStart && id != 110 && projectionIndex(id) < len(projections)
}
func projectionA16(id uint32) bool { return id >= 103 && id <= 107 || id >= 111 && id <= 119 }
func quantizedMode(id uint32) bool { return projectionMode(id) && id >= 94 }

func (x problem) encodeProjection(req []byte, id uint32) ([]byte, int, bool) {
	if (id >= 103 && x.k > 512) || x.n != 1 || len(x.b) != x.k || !projectionMode(id) || (id == 95 && x.m%2 != 0) {
		return nil, 0, false
	}
	p, ok := fm.PackProjection(x.a, x.m, x.k, projections[projectionIndex(id)].layout)
	if !ok {
		return nil, 0, false
	}
	if p.Bits() < 32 {
		if projectionA16(id) {
			if _, ok := fm.QuantizeActivation16(make([]int16, x.k), x.b); !ok {
				return nil, 0, false
			}
		} else if _, ok := fm.QuantizeActivation(make([]int8, x.k), x.b); !ok {
			return nil, 0, false
		}
	}
	req = slices.Grow(req, p.Bytes()+4*x.k)
	return floats(p.AppendTo(req), x.b), p.Bytes(), true
}

// Validate the quantized answer independently of the wire layout and
// assembly. Compute the quantizer from the original FP32 values and
// accumulate in int64. The additional error statistics still compare the
// returned floats with the unquantized, correctly rounded FP64 reference.
func verifyProjection(r []byte, x problem, mode uint32) (comparison, error) {
	var v comparison
	if !quantizedMode(mode) || len(r) != 16+4*x.m || x.n != 1 || len(x.a) != x.m*x.k || len(x.b) != x.k {
		return v, fmt.Errorf("invalid quantized projection")
	}
	group := x.k
	if mode == 101 || mode == 102 {
		group = 32
	}
	if group == 0 || x.k%group != 0 {
		return v, fmt.Errorf("invalid block size")
	}
	limit := float32(127)
	if mode >= 111 && mode <= 118 {
		limit = 31
	}
	if mode >= 98 && mode <= 101 || mode == 104 || mode == 106 || mode == 109 || mode == 119 {
		limit = 7
	}
	var peak float32
	for _, z := range x.b {
		peak = max(peak, z, -z)
	}
	activation := float32(127)
	if projectionA16(mode) {
		activation = 32767
	}
	sx := peak / activation
	q := make([]int64, x.k)
	if peak > 0 {
		mul := activation / peak
		for i, z := range x.b {
			q[i] = int64(math.RoundToEven(float64(float32(z * mul))))
		}
	}
	for i := 0; i < x.m; i++ {
		var exact, norm float64
		var want float32
		for j := 0; j < x.k; j += group {
			w := x.a[i*x.k+j : i*x.k+j+group]
			var largest float32
			for _, z := range w {
				largest = max(largest, z, -z)
			}
			sw := largest / limit
			var d int64
			for l, z := range w {
				if sw != 0 {
					d += q[j+l] * int64(math.RoundToEven(float64(z/sw)))
				}
				f := float64(z) * float64(x.b[j+l])
				exact += f
				norm += math.Abs(f)
			}
			want += float32(float32(float32(d)*sx) * sw)
		}
		got := math.Float32frombits(word(r, i+4))
		if got != want || math.IsInf(float64(got), 0) {
			return v, fmt.Errorf("quantized projection differs at %d: got %.9g want %.9g", i, got, want)
		}
		if got != float32(exact) {
			v.different++
		}
		v.worst = max(v.worst, math.Abs(exact-float64(got))/max(1e-30, norm))
	}
	return v, nil
}

func verifyMode(r []byte, x problem, mode uint32, original io.ReaderAt) (comparison, string, error) {
	if quantizedMode(mode) {
		v, err := verifyProjection(r, x, mode)
		return v, "go-integer-and-fp64", err
	}
	return verifyOriginal(r, x, original)
}
