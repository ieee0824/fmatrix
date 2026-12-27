//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && votesprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var VotesNames = [...]string{"direct-or-csr", "fast4", "rot8", "active3", "guard", "live", "price", "single", "flat4", "right4", "left4", "both4", "lower", "upper"}

func PrepareVotes(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(VotesNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareSuffixes([...]int{0, 1, 2, 3, 5, 8}[id], a, m, k)
	}
	p, err := indexpanel.PackVotes(a, m, k, coindex.VoteMode(id-6))
	if err != nil {
		return nil, err
	}
	return p, nil
}
