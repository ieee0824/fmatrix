//go:build arm.6 && armprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && censusprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var CensusNames = [...]string{
	"hash", "rules", "bits", "fan", "gate", "unique",
}

func PrepareCensus(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(CensusNames) {
		return nil, indexpanel.ErrShape
	}
	p, err := indexpanel.PackCensus(a, m, k, indexpanel.CensusMode(id))
	if err != nil {
		return nil, err
	}
	return p, nil
}
