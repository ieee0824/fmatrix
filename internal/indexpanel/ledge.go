//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && variedprobe && ledgeprobe)

package indexpanel

import "encoding/binary"

// PackLedge leaves RelayProfit unchanged when the active table span
// fits in kib KiB. This threshold includes internal gaps but
// excludes the donor and temporary table. The actual read path is
// identical to PackShadeRelay and never consults the threshold.
func PackLedge(a []int8, m, k, start, kib int) (*RelayPlan, error) {
	if kib < 8 || kib > 16 || kib&1 != 0 {
		return nil, ErrShape
	}
	p, err := PackRelay(a, m, k, start, RelayProfit)
	if err != nil {
		return nil, err
	}
	if ledgeOver(p.data, kib) {
		shadeOrder(p, ShadeTwo, false)
	}
	return p, nil
}

func ledgeOver(d []byte, kib int) bool {
	end := int(binary.LittleEndian.Uint16(d[4:]))
	donor := int(binary.LittleEndian.Uint16(d[6:]))
	return end-donor > kib*128
}
