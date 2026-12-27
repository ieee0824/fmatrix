//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var PairtrapNames = [...]string{"direct-or-csr", "fast4", "rot8", "active3", "gain", "graph", "guard"}

func PreparePairtrap(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PairtrapNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareWidekeys(id, a, m, k)
	}
	p, err := indexpanel.PackMerged(a, m, k, coindex.MergeRule(id-4))
	if err != nil {
		return nil, err
	}
	return p, nil
}
