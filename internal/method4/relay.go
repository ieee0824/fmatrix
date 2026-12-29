//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var RelayNames = [...]string{"direct-or-csr", "fast4", "rot8", "word4", "word8", "word-rot", "track", "live", "word", "wide", "sign-all", "keep", "events", "cover", "profit", "space", "rewrite", "copyprofit"}

func PrepareRelay(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RelayNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id < 10 {
		return PrepareRegscan([...]int{0, 1, 2, 5, 6, 7, 4, 9, 13, 15}[id], a, m, k)
	}
	if id == 10 {
		return PrepareA32(8, a, m, k)
	}
	mode := [...]indexpanel.RelayMode{
		indexpanel.RelayKeep, indexpanel.RelayEvents, indexpanel.RelayCover, indexpanel.RelayProfit,
		indexpanel.RelaySpace, indexpanel.RelayRewrite, indexpanel.RelayProfit,
	}[id-11]
	return indexpanel.PackRelay(a, m, k, 16, mode)
}
