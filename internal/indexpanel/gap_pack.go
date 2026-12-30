//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe)

package indexpanel

import "encoding/binary"

// GapPlace locates the existing temporary subtables. All layouts
// occupy the same space. In particular the donor never moves.
type GapPlace uint8

const (
	GapFront GapPlace = iota
	GapMiddle
	GapBack
	GapAuto
)

type GapPlan struct{ relay RelayPlan }

func (p *GapPlan) Bytes() int    { return p.relay.Bytes() }
func (p *GapPlan) WorkLen4() int { return p.relay.WorkLen4() }

// gapBases returns absolute positions in eight-byte entries. Conversion
// frees the old one-byte shifts: the row stream includes them already.
func gapBases(d []byte) (tmp, first, span int) {
	j := relayHeader + 2
	tmp = int(d[j]) | int(d[j+relayMeta])<<8
	first = int(d[j+2*relayMeta]) * 32
	span = int(binary.LittleEndian.Uint16(d[2:]))
	return
}

// Take ownership of a three-word, two-base plan. The fourth case is
// decided from the left input alone. Do not consult the right matrix.
func gapConvert(src *NinePlan, place GapPlace) (*GapPlan, error) {
	if src == nil || src.mode != NinePipe || place > GapAuto {
		return nil, ErrShape
	}
	d := src.relay.data
	step := int(binary.LittleEndian.Uint16(d[2:]))
	capacity := int(binary.LittleEndian.Uint16(d[4:])) - int(binary.LittleEndian.Uint16(d[6:]))
	scratch := 32 * (1 + int(d[0]>>4))
	if place == GapAuto {
		place = GapFront
		if step == 256 {
			place = GapMiddle
		}
	}
	// physical order follows dictionary order, including slack.
	at, tmp, first, span := 0, 0, scratch, 5*step
	switch place {
	case GapMiddle:
		at, tmp, first, span = 5, ninePos(d, 5), 0, 5*step+scratch
	case GapBack:
		at, tmp, first = 9, capacity, 0
	}
	for h := at; h < 1+int(d[0]&15); h++ {
		k := relayHeader + h*relayMeta
		pos := ninePos(d, h) + scratch
		binary.LittleEndian.PutUint16(d[k+4:], uint16(pos))
	}
	j := relayHeader + 2
	d[j], d[j+relayMeta], d[j+2*relayMeta] = byte(tmp), byte(tmp>>8), byte(first/32)
	binary.LittleEndian.PutUint16(d[2:], uint16(span))
	return &GapPlan{relay: src.relay}, nil
}
