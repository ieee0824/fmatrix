//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && digitprobe && partialprobe))

package method4

import "fmatrix/internal/indexpanel"

var PartialNames = [...]string{"dense", "direct-or-csr", "lut4", "lut8", "fast4", "build8", "wide16", "half15", "half14", "mixed16", "mixed15", "half16", "wide16-go", "half15-go", "half14-go"}

type partialGo struct{ *indexpanel.PartialPlan }

func (p partialGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

type partialOld struct{ *indexpanel.PartialPlan }

func (p partialOld) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulLegacy4(dst, b, w) }

func PreparePartial(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PartialNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareDigit([...]int{0, 2, 4, 5}[id], a, m, k)
	}
	mode := [...]indexpanel.PartialMode{
		indexpanel.PartialFull32, indexpanel.PartialFull16, indexpanel.PartialFull16,
		indexpanel.PartialHalf15, indexpanel.PartialHalf14, indexpanel.PartialMixed16,
		indexpanel.PartialMixed15, indexpanel.PartialHalf16, indexpanel.PartialFull16,
		indexpanel.PartialHalf15, indexpanel.PartialHalf14,
	}[id-4]
	p, err := indexpanel.PackPartial(a, m, k, mode)
	if err != nil {
		return nil, err
	}
	if id == 5 {
		return partialOld{p}, nil
	}
	if id >= 12 {
		return partialGo{p}, nil
	}
	return p, nil
}
