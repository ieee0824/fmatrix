//go:build armprobe && arm && arm.6 && pitchprobe && paintprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var LayoutNames = [...]string{
	"dense", "direct-or-csr", "lut4", "lut8",
	"p0", "p32", "p64", "p128", "p0-shift", "p32-shift", "p64-shift", "p128-shift",
	"xor-zero", "xor-common", "xor-step", "xor-code", "xor-alt", "sign-zero", "sign-code",
}

func PrepareLayout(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(LayoutNames) {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PreparePaint(id, a, m, k)
	}
	if id < 12 {
		spacing := [...]int{2048, 2080, 2112, 2176}
		return indexpanel.PackPitch(a, m, k, spacing[(id-4)&3], 32*((id-4)/4))
	}
	return indexpanel.PackLayout(a, m, k, indexpanel.LUTLayout(id-12))
}
