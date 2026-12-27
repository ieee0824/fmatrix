//go:build armprobe && arm && arm.6 && pitchprobe && paintprobe && stripsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var StripsNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8", "sign-code",
	"room", "peak", "tight", "weave", "pair",
}

func PrepareStrips(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(StripsNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PreparePaint(id, a, m, k)
	}
	if id == 4 {
		return indexpanel.PackLayout(a, m, k, indexpanel.LayoutSignCode)
	}
	return indexpanel.PackStrips(a, m, k, indexpanel.StripMode(id-5))
}
