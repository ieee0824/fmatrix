//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var BundleNames = [...]string{"direct-or-csr", "fast4", "rot8", "word4", "word8", "word-rot", "track", "live", "word", "wide", "sign-all", "keep", "events", "cover", "profit", "fill", "trim", "paid", "bundle", "copybundle"}

func PrepareBundle(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BundleNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id < 15 {
		return PrepareRelay(id, a, m, k)
	}
	mode := [...]indexpanel.BundleMode{
		indexpanel.BundleFill, indexpanel.BundleTrim, indexpanel.BundlePaid,
		indexpanel.BundleBest, indexpanel.BundleBest,
	}[id-15]
	return indexpanel.PackBundle(a, m, k, 16, mode)
}
