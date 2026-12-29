//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe)

package indexpanel

import "encoding/binary"

// Two's-complement negation independent in all four 16-bit lanes.
func affineNeg(x uint64) uint64 {
	return roundAdd(^x, 0x0001000100010001, false)
}

// The ordinary transform returns the signed sum over the selected
// parities. Add the negative columns' constant term or, for a table
// complement, subtract the result from the positive column sum.
func affinePortable(w []uint32, b []int8, entries []byte, n, neg int, plus bool) {
	var center uint64
	for i := 0; i < 2*neg; i += 2 {
		x := codeInput(b, int(entries[i+1]), false)
		gridIncrease(w, int(entries[i]), affineNeg(x))
		if !plus {
			center = roundAdd(center, x, false)
		}
	}
	if plus {
		for i := 2 * neg; i < len(entries); i += 2 {
			center = roundAdd(center, codeInput(b, int(entries[i+1]), false), false)
		}
	}
	gridTransform(w, n)
	for i := range n {
		v := roundEntry(w, i)
		if plus {
			v = affineNeg(v)
		}
		putRoundEntry(w, i, roundAdd(center, v, false))
	}
}

func affineTable(w []uint32, b []int8, z []byte, scalar bool) []byte {
	flags := z[0]
	z = z[1:]
	if flags == 0 {
		return mendTable(w, b, z, scalar)
	}
	neg, plus := int(flags&127), flags>>7 != 0
	minus := int(binary.LittleEndian.Uint16(z))
	down := z[2 : 2+2*minus]
	z = z[2+2*minus:]
	n, full, dups := 1<<z[0], int(z[1]), int(z[2])
	extra := int(binary.LittleEndian.Uint16(z[3:]))
	z = z[walshHeader:]
	entries := z[:2*full]
	clear(w[:2*n])
	z = foundScatter(w, b, z[2*neg:], full-neg, scalar)
	if scalar || !affineFinishNative(w, b, entries, n, neg, plus) {
		affinePortable(w, b, entries, n, neg, plus)
	}
	// Both signs apply only after copying the entire unmodified word.
	for range dups {
		putRoundEntry(w, int(z[0]), roundEntry(w, int(z[1])))
		z = z[2:]
	}
	z = foundScatter(w, b, z, extra, scalar)
	if minus > 0 && (scalar || !mendSubtractNative(w, b, down, minus)) {
		for i := 0; i < len(down); i += 2 {
			gridIncrease(w, int(down[i]), affineNeg(codeInput(b, int(down[i+1]), false)))
		}
	}
	return z
}

func (p *AffinePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.ordinary != nil {
		return p.ordinary.Mul4(dst, b, w)
	}
	z := affineTable(w[:512], b, p.data[2*p.m:], p.scalar)
	affineTable(w[512:1024], b, z, p.scalar)
	return p.scan(dst, w)
}
