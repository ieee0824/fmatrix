//go:build !armprobe || (lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// Each plan produced here reuses the existing reader byte for byte.
// Keep an ordinary Go implementation beside the ARMv6 path, so the
// price of the gather can be measured independently of multiplication.
const (
	lanesRows  = iota // signs44, plain bits
	lanesPairs        // rawpass, two consecutive words per pass
	lanesQuads        // four groups of m words, reversed A,C,E
)

// Add one modulo 256 in each lane. Clearing the high bits before
// adding prevents carry across lanes. Keep the OR of every result:
// all bytes must be either 0 (-1) or 2 (+1), without early exits.
func signQuad(a []int8) uint32 {
	x := uint32(uint8(a[0])) | uint32(uint8(a[1]))<<8 |
		uint32(uint8(a[2]))<<16 | uint32(uint8(a[3]))<<24
	return ((x & 0x7f7f7f7f) + 0x01010101) ^ (x & 0x80808080)
}

func signTranspose(a []int8) (word, flags uint32) {
	_ = a[31]
	p, q, r, s := signQuad(a), signQuad(a[4:]), signQuad(a[8:]), signQuad(a[12:])
	t, u, v, w := signQuad(a[16:]), signQuad(a[20:]), signQuad(a[24:]), signQuad(a[28:])
	flags = p | q | r | s | t | u | v | w
	word = p>>1 | q<<3 | r | s<<4 | t<<1 | u<<5 | v<<2 | w<<6
	// Exchange bit positions 0 and 3 of the index, then 1 and 4.
	x := (word ^ word>>7) & 0x00aa00aa
	word ^= x | x<<7
	x = (word ^ word>>14) & 0x0000cccc
	word ^= x | x<<14
	return
}

// Four groups of five signs followed by two of six. Truncate the
// inverse Gray shifts independently at the six group boundaries.
func signPairRanks(word uint32) uint32 {
	word ^= word >> 1 & 0x7df7bdef
	word ^= word >> 2 & 0x3cf39ce7
	return word ^ (word >> 4 & 0x0c308421)
}

func signLanesGo(dst []byte, a []int8, m, layout int) bool {
	var bad uint32
	for i := range m {
		for j := range 4 {
			word, flags := signTranspose(a[128*i+32*j:])
			bad |= flags
			at := 4*i + j
			switch layout {
			case lanesPairs:
				word = signPairRanks(word)
				at = (j/2)*2*m + 2*i + (j & 1)
			case lanesQuads:
				word = seamRanks(word)
				at = j*m + i
			}
			binary.LittleEndian.PutUint32(dst[4*at:], word)
		}
	}
	return bad&^0x02020202 == 0
}

func signLaneData(a []int8, m, k, layout int, native bool) ([]byte, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	dst := make([]byte, 16*m)
	if native {
		if ran, ok := nativeSignLanes(dst, a, m, layout); ran {
			if !ok {
				return nil, ErrShape
			}
			return dst, nil
		}
	}
	if !signLanesGo(dst, a, m, layout) {
		return nil, ErrShape
	}
	return dst, nil
}

func PackTritSignsLanes(a []int8, m, k int, native bool) (*TritSigns, error) {
	data, e := signLaneData(a, m, k, lanesRows, native)
	if e != nil {
		return nil, e
	}
	return &TritSigns{data: data, m: m, mode: 1}, nil
}

func PackSignPassesLanes(a []int8, m, k int, native bool) (*SignPasses, error) {
	data, e := signLaneData(a, m, k, lanesPairs, native)
	if e != nil {
		return nil, e
	}
	return &SignPasses{data: data, m: m, mode: 1}, nil
}

func PackSignSeamsLanes(a []int8, m, k, mode int, native bool) (*SignSeams, error) {
	if mode < 0 || mode >= seamModes {
		return nil, ErrShape
	}
	data, e := signLaneData(a, m, k, lanesQuads, native)
	if e != nil {
		return nil, e
	}
	return &SignSeams{data: data, m: m, mode: mode}, nil
}
