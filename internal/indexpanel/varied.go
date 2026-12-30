//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && variedprobe)

package indexpanel

import "encoding/binary"

// PackVaried leaves RelayProfit unchanged when the active table span
// fits in ways*128 lines. This threshold includes internal gaps but
// excludes the donor and temporary table. The actual read path is
// identical to PackShadeRelay and never consults the threshold.
func PackVaried(a []int8, m, k, start, ways int) (*RelayPlan, error) {
	if ways != 3 && ways != 4 {
		return nil, ErrShape
	}
	p, err := PackRelay(a, m, k, start, RelayProfit)
	if err != nil {
		return nil, err
	}
	if shadeOver(p.data, ways) {
		shadeOrder(p, ShadeTwo, false)
	}
	return p, nil
}

func shadeOver(d []byte, ways int) bool {
	end := int(binary.LittleEndian.Uint16(d[4:]))
	donor := int(binary.LittleEndian.Uint16(d[6:]))
	return end-donor > ways*128*4
}
