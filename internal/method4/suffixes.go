//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var SuffixesNames = [...]string{"direct-or-csr", "fast4", "rot8", "active3", "gain", "guard", "edge8", "edge1", "live", "long"}

func PrepareSuffixes(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(SuffixesNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		if id == 5 {
			id = 6
		} // omit graph, keep guard
		return PreparePairtrap(id, a, m, k)
	}
	p, err := indexpanel.PackSuffixes(a, m, k, indexpanel.BitCutMode(id-6))
	if err != nil {
		return nil, err
	}
	return p, nil
}
