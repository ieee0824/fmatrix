//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var ShortenNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "small", "word4", "word8", "word-rot", "batched", "flat", "stream", "prefix16", "plain", "codes", "track", "copytrack"}

func PrepareShorten(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ShortenNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3, 4, 5, 6, 7:
		return PrepareJump(id, a, m, k)
	case 8:
		return PrepareJump(13, a, m, k)
	case 11:
		return PreparePeel(7, a, m, k)
	}
	mode := [...]indexpanel.ShortMode{
		9: indexpanel.ShortFlat, 10: indexpanel.ShortStream,
		12: indexpanel.ShortPlain, 13: indexpanel.ShortCodes, 14: indexpanel.ShortTrack, 15: indexpanel.ShortTrack,
	}[id]
	return indexpanel.PackShorten(a, m, k, 16, mode)
}
