//go:build armprobe && arm && arm.6 && zerofastprobe && paintprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var FastNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "pick24", "pick16", "plus16", "plus12", "pocket", "paint16", "paint12",
	"arm-pick24", "arm-pick16", "arm-paint16", "arm-paint12",
}

type pickZero struct{ *indexpanel.PickPlan }

func (p pickZero) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulZero4(dst, b, w) }
func (p pickZero) WorkLen4() int                                { return p.ZeroWorkLen4() }

type paintZero struct{ *indexpanel.PaintPlan }

func (p paintZero) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulZero4(dst, b, w) }

func PrepareFast(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(FastNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 11 {
		return PreparePaint(id, a, m, k)
	}
	if id < 13 {
		p, err := indexpanel.PackPick(a, m, k, 64, 56, id == 12)
		if err != nil {
			return nil, err
		}
		return pickZero{p}, nil
	}
	p, err := indexpanel.PackPaint(a, m, k, 64, 56, id == 14)
	if err != nil {
		return nil, err
	}
	return paintZero{p}, nil
}
