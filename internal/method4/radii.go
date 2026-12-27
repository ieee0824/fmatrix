//go:build armprobe && arm && arm.6 && pitchprobe && paintprobe && stripsprobe && radiiprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var RadiiNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "tight", "zero", "step", "code", "fit", "vote", "box",
}

func PrepareRadii(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(RadiiNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PreparePaint(id, a, m, k)
	}
	if id == 4 {
		return indexpanel.PackStrips(a, m, k, indexpanel.StripTight)
	}
	p, err := indexpanel.PackRadii(a, m, k, indexpanel.RadiusMode(id-5))
	if err != nil {
		return nil, err
	}
	return p, nil
}
