//go:build arm.6 && armprobe && octetprobe && rotorprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var OctetsNames = [...]string{"dense", "direct-or-csr", "fast4", "fast8", "rot8", "go4", "word4", "word8", "word-rot"}

func PrepareOctets(id int, a []int8, m, k int) (Plan, error) {
	if k != 128 || id < 0 || id >= len(OctetsNames) {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1:
		return PrepareTwins(id, a, m, k)
	case 2, 3:
		return PrepareTwins(id+4, a, m, k)
	case 4:
		return PrepareRotor(11, a, m, k)
	case 5, 6:
		return indexpanel.PackWordTwins(a, m, k, 4, id == 6)
	case 7:
		return indexpanel.PackWordTwins(a, m, k, 8, true)
	default:
		return indexpanel.PackWordRotor(a, m, k)
	}
}
