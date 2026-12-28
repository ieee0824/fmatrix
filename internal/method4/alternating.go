//go:build arm.6 && armprobe && alternatingprobe && octetprobe && rotorprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var AlternatingNames = [...]string{
	"dense", "direct-or-csr", "word4", "word-rot", "index", "single", "runs", "split", "separate", "shared",
}

func PrepareAlternating(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(AlternatingNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareOctets([...]int{0, 1, 6, 8}[id], a, m, k)
	}
	p, e := indexpanel.PackAlternating(a, m, k, indexpanel.AlternatingMode(id-4))
	if e != nil {
		return nil, e
	}
	return p, nil
}
