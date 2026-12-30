//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe)

package indexpanel

import "encoding/binary"

// RegScanMode changes the final gather of the same prefix table. Use
// PackRegScan to retain an independent plan without mutating the source.
type RegScanMode uint8

const (
	RegOriginal RegScanMode = iota
	RegByte                 // start from the first term, using fixed bases where possible
	RegPad                  // alignment-only control for RegByte
	RegWord                 // read continuous aligned words across row boundaries
	RegTurn                 // sweep groups in both directions, unchanged bytes
	RegWide                 // as RegTurn, except 10 groups occupy three words per row
)

type RegScanPlan struct {
	cuts BitCutPlan
	pad  int
	mode RegScanMode
}

func PackRegPrefix(a []int8, m, k, start int, mode RegScanMode) (*RegScanPlan, error) {
	p, err := PackShorten(a, m, k, start, ShortTrack)
	if err != nil {
		return nil, err
	}
	return PackRegScan(p.ordinary, mode)
}

// Four fixed table bases are 0, 3p, 6p, 9p words from the start.
// Group g stores its ID plus (g mod 3)*p. Four unmodified byte IDs,
// three 10-bit offsets and three more offsets fit in twelve bytes.
// p <= 256 and a code <= 255, so even the largest offset fits.
// Bit 31 of the last word terminates the ARM loop without another load.
func regEncodeTen(out, src []byte, pitch int) {
	for len(src) > 0 {
		w := uint32(src[0]) | uint32(src[3])<<8 | uint32(src[6])<<16 | uint32(src[9])<<24
		u := uint32(2*pitch+int(src[2])) | uint32(2*pitch+int(src[5]))<<10 | uint32(2*pitch+int(src[8]))<<20
		v := uint32(pitch+int(src[1])) | uint32(pitch+int(src[4]))<<10 | uint32(pitch+int(src[7]))<<20
		if len(src) == 10 {
			v |= 1 << 31
		}
		binary.LittleEndian.PutUint32(out, w)
		binary.LittleEndian.PutUint32(out[4:], u)
		binary.LittleEndian.PutUint32(out[8:], v)
		src = src[10:]
		out = out[12:]
	}
}

func PackRegScan(src *BitCutPlan, mode RegScanMode) (*RegScanPlan, error) {
	if src == nil || src.m < 1 || src.k < 1 || len(src.data) < stripHeader || mode > RegWide {
		return nil, ErrShape
	}
	g := src.Groups()
	head := len(src.data) - g*src.m
	if head < stripHeader+4*g {
		return nil, ErrShape
	}
	p := &RegScanPlan{cuts: *src, mode: mode}
	if mode >= RegPad {
		p.pad = (-head) & 3
		extra := 0
		if g == 10 && mode == RegWide {
			extra = 2 * src.m
		}
		if p.pad != 0 || extra != 0 {
			p.cuts.data = make([]byte, p.pad+len(src.data)+extra)[p.pad:]
			copy(p.cuts.data, src.data[:head])
			if extra > 0 {
				step := int(binary.LittleEndian.Uint16(src.data[1:]))
				regEncodeTen(p.cuts.data[head:], src.data[head:], step)
			} else {
				copy(p.cuts.data[head:], src.data[head:])
			}
		}
	}
	return p, nil
}

func (p *RegScanPlan) Bytes() int    { return len(p.cuts.data) + p.pad }
func (p *RegScanPlan) WorkLen4() int { return p.cuts.WorkLen4() }
func (p *RegScanPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.cuts.m <= 0 || len(dst) != 4*p.cuts.m || len(b) != 4*p.cuts.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.scanNative(dst, b, w) {
		return nil
	}
	if p.mode != RegWide || p.cuts.Groups() != 10 {
		return p.cuts.Mul4(dst, b, w)
	}
	p.wideGo(dst, b, w)
	return nil
}

// Same scratch layout as BitCutPlan. Decode relative positions directly;
// do not unpack another row stream in the portable path.
func (p *RegScanPlan) wideGo(dst []int32, b []int8, w []uint32) {
	data := p.cuts.data
	step := int(binary.LittleEndian.Uint16(data[1:]))
	at := stripHeader + 40
	split := 64 * p.cuts.MaxWidth()
	tmp, table := w[:split:split], w[split:]
	for j := range 10 {
		pos := stripHeader + 4*j
		size := (int(data[pos]) + 7) / 8
		off, q := int(data[pos+2]), 1+int(data[pos+3])
		for h := range 2 * size {
			var terms [4]uint64
			for d, g := range data[at : at+4] {
				terms[d] = codeInput(b, int(g), false)
			}
			at += 4
			roundBlockGo(tmp[h*32:], 0, terms[:], false)
		}
		for i := range q {
			var sum uint64
			for h, x := range data[at : at+size] {
				sum = roundAdd(sum, roundEntry(tmp, 32*h+int(x&15)), false)
				sum = roundAdd(sum, roundEntry(tmp, 32*h+16+int(x>>4)), false)
			}
			at += size
			putRoundEntry(table, step*j+off+i, sum)
		}
	}
	for i := range p.cuts.m {
		var sum uint64
		for j, x := range data[at : at+4] {
			sum = roundAdd(sum, roundEntry(table, 3*j*step+int(x)), false)
		}
		for h := range 2 {
			key := binary.LittleEndian.Uint32(data[at+4+4*h:])
			for j := range 3 {
				sum = roundAdd(sum, roundEntry(table, 3*j*step+int(key&1023)), false)
				key >>= 10
			}
		}
		projectStore(dst[4*i:], sum)
		at += 12
	}
}
