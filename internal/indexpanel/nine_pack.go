//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe)

package indexpanel

import "encoding/binary"

// NineMode changes only the scan representation. The 9 original
// dictionaries, optional donor and row assignments do not change.
type NineMode uint8

const (
	NineOrdinary NineMode = iota
	NineTriple            // three positive bases, three 10-bit keys per word
	NineDouble            // two positive bases, three 11+11+10 words
	NinePipe              // Double with pipelined row/entry reads
	NineMirror            // one byte per table, signed offsets, shift finished tables
	NineSeed              // same stream, shift one 16-entry subtable during construction
)

type NinePlan struct {
	relay RelayPlan
	mode  NineMode
}

func (p *NinePlan) Bytes() int    { return p.relay.Bytes() }
func (p *NinePlan) WorkLen4() int { return p.relay.WorkLen4() }

func (p *NinePlan) stride() int {
	if p.mode >= NineTriple && p.mode <= NinePipe {
		return 12
	}
	return 9
}

func ninePos(d []byte, h int) int {
	return int(binary.LittleEndian.Uint16(d[relayHeader+h*relayMeta+4:]))
}

func nineSize(d []byte, h int) int {
	j := relayHeader + h*relayMeta
	return 1 + int(d[j+1]) + int(d[j+3])
}

// Each even group is the right table, immediately followed in the
// dictionary stream by its left neighbor. Building in that order makes
// R[0] available before the first subtable of L is read.
func nineLayout(d []byte, mirror bool) int {
	var start [10]int
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	donor := int(binary.LittleEndian.Uint16(d[6:]))
	end := int(binary.LittleEndian.Uint16(d[4:])) - donor
	if !mirror {
		for j := range 9 {
			start[j] = j*pitch + int(d[relayHeader+j*relayMeta+2])
		}
	} else {
		end = 0
		for r := 0; r < 8; r += 2 {
			left, right := nineSize(d, r+1), nineSize(d, r)
			start[r+1], start[r] = end, end+left
			end += left + right
			// Reuse the old byte shift as the distance from the base
			// to R[0] on even entries, and a shared-pivot flag on odd.
			j := relayHeader + r*relayMeta + 2
			d[j], d[j+relayMeta] = 0, 0
			if right < 256 {
				d[j] = 1
			} else if left == 256 {
				d[j+relayMeta] = 1
			}
			if r == 6 {
				end = start[r] - int(d[j]) + 256
			}
		}
		start[8] = end
		end += nineSize(d, 8)
		d[relayHeader+8*relayMeta+2] = 0
		binary.LittleEndian.PutUint16(d[4:], uint16(end+donor))
	}
	start[9] = end
	// Rewrites are excluded. Their two-byte count can hold the new
	// absolute table position without increasing retained metadata.
	n := 1 + int(d[0]&15)
	for j := range n {
		binary.LittleEndian.PutUint16(d[relayHeader+j*relayMeta+4:], uint16(start[j]))
	}
	return end
}

// Bytes already include the old pitch-relative offset. Keys cannot
// exceed 255+2*256 (triple) or 255+4*256 (double). Bit 31 of word 1
// is free because its highest lane holds group 5, with offset <=255.
func nineWide(dst, src []byte, pitch int, triple bool) {
	for len(src) > 0 {
		var a, b, c uint32
		if triple {
			a = uint32(src[0]) | uint32(pitch+int(src[1]))<<10 | uint32(2*pitch+int(src[2]))<<20
			b = uint32(src[3]) | uint32(pitch+int(src[4]))<<10 | uint32(2*pitch+int(src[5]))<<20
			c = uint32(src[6]) | uint32(pitch+int(src[7]))<<10 | uint32(2*pitch+int(src[8]))<<20
		} else {
			a = uint32(src[0]) | uint32(pitch+int(src[1]))<<11 | uint32(2*pitch+int(src[2]))<<22
			b = uint32(3*pitch+int(src[3])) | uint32(4*pitch+int(src[4]))<<11 | uint32(src[5])<<22
			c = uint32(pitch+int(src[6])) | uint32(2*pitch+int(src[7]))<<11 | uint32(3*pitch+int(src[8]))<<22
		}
		if len(src) == 9 {
			b |= 1 << 31
		}
		binary.LittleEndian.PutUint32(dst, a)
		binary.LittleEndian.PutUint32(dst[4:], b)
		binary.LittleEndian.PutUint32(dst[8:], c)
		src, dst = src[9:], dst[12:]
	}
}

func nineSigned(d, rows []byte, offset [9]byte) {
	var plus [9]byte
	for r := 0; r < 8; r += 2 {
		adjust := d[relayHeader+r*relayMeta+2]
		plus[r] = adjust - offset[r]
		plus[r+1] = byte(nineSize(d, r+1)) - adjust + offset[r+1]
	}
	for len(rows) > 0 {
		// If both sizes are 256, left ID 0 maps to minus zero, the
		// right table's first entry. The shifted value agrees there.
		for j := 0; j < 8; j += 2 {
			rows[j] += plus[j]
			rows[j+1] = plus[j+1] - rows[j+1]
		}
		rows[8] -= offset[8]
		rows = rows[9:]
	}
}

// Take ownership of an unshared plan. Its nine regular tables can
// have been built with or without a tenth table for sparse corrections.
func nineConvert(src *RelayPlan, mode NineMode) (*NinePlan, error) {
	if src == nil || src.Groups() != 9 || mode > NineZero {
		return nil, ErrShape
	}
	d := src.data
	n := 1 + int(d[0]&15)
	at := relayHeader + n*relayMeta
	var offset [9]byte
	for i := range n {
		h := relayHeader + i*relayMeta
		if binary.LittleEndian.Uint16(d[h+4:]) != 0 {
			return nil, ErrShape
		}
		at += (9+int(d[h+1]))*((int(d[h])+7)/8) + 2*int(d[h+3])
		if i < 9 {
			offset[i] = d[h+2]
		}
	}
	at = (at + 3) &^ 3
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	nineLayout(d, mode >= NineMirror)
	if mode == NineZero {
		nineUseZero(d, at, src.m, n)
		mode = NineSeed
	}
	right := at + 9*src.m
	result := &NinePlan{relay: *src, mode: mode}
	if result.stride() == 12 {
		ending := at + 12*src.m
		var events []byte
		if right < len(d) {
			events = d[(right+1)&^1:]
		}
		data := make([]byte, ending+len(events))
		copy(data, d[:at])
		nineWide(data[at:ending], d[at:right], pitch, mode == NineTriple)
		copy(data[ending:], events)
		result.relay.data = data
	} else if mode >= NineMirror {
		nineSigned(d, d[at:right], offset)
	}
	return result, nil
}

func PackNine(a []int8, m, k, start int, bundle bool, mode NineMode) (*NinePlan, error) {
	if mode > NineZero {
		return nil, ErrShape
	}
	var src *RelayPlan
	var err error
	if bundle {
		src, err = PackBundle(a, m, k, start, BundleBest)
	} else {
		src, err = PackRelay(a, m, k, start, RelayProfit)
	}
	if err != nil {
		return nil, err
	}
	return nineConvert(src, mode)
}
