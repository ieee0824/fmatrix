//go:build arm.6 && armprobe && paintprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && corpus128probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Corpus128Names = [...]string{
	"dense", "direct-or-csr", "fast4", "fast8", "rot8", "fast-tight", "fast-pair", "greedy", "match",
	"solo", "ops", "space", "fit", "join", "active1", "active2", "active3",
}

func PrepareCorpus128(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(Corpus128Names) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	name := Corpus128Names[id]
	switch name {
	case "active1", "active2", "active3":
		p, err := indexpanel.PackActiveTrios(a, m, k, int(name[len(name)-1]-'0'))
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	for j, s := range TwinsNames {
		if name == s {
			return PrepareTwins(j, a, m, k)
		}
	}
	for j, s := range TriosNames {
		if name == s {
			return PrepareTrios(j, a, m, k)
		}
	}
	for j, s := range HingeNames {
		if name == s {
			return PrepareHinge(j, a, m, k)
		}
	}
	return nil, indexpanel.ErrShape
}
