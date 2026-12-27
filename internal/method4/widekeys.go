//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var WidekeysNames = [...]string{"direct-or-csr", "fast4", "rot8", "active3", "wide3", "wide4", "wide"}

func PrepareWidekeys(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(WidekeysNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		for j, name := range Corpus128Names {
			if name == WidekeysNames[id] {
				return PrepareCorpus128(j, a, m, k)
			}
		}
		return nil, indexpanel.ErrShape
	}
	p, err := indexpanel.PackWide(a, m, k, [...]int{3, 4, 16}[id-4], coindex.Operations)
	if err != nil {
		return nil, err
	}
	return p, nil
}
