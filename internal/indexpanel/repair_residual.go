//go:build !armprobe || repairprobe

package indexpanel

import "math/bits"

// One 16-bit payload plus a 16-bit forward distance. Word 0x0000ffff
// skips 65536 rows and is always followed by another word.
func appendCorrection(data []uint32, cursor, i int, value uint16) ([]uint32, int) {
	for i-cursor >= 65536 {
		data = append(data, 65535)
		cursor += 65536
	}
	return append(data, uint32(i-cursor)|uint32(value)<<16), i + 1
}

type repairDictionary struct {
	start []uint32
	terms []projectionTerm
	count int
}

// Equal check values imply equal discrepancies. On subtracting the
// checks for two binary rows all constants cancel. Each numerator
// difference then has magnitude <= den + sum(abs(coef)), strictly
// below the radix in smallChart.certificate. Reducing from low to
// high digits proves exact equality, even when all 64 bits are used.
//
// Keep x's original independent columns. The correction x-lift(mask)
// is computed once per distinct discrepancy in the same uint16 ring
// used by Projection. Free columns cancel exactly.
func (d *repairDictionary) add(live []byte, p *Projection, mask uint32, row []byte) {
	var delta [256]uint16
	for _, j := range row {
		delta[j] = 1
	}
	subtract := func(k int) {
		for _, term := range p.terms[p.offsets[k]:p.offsets[k+1]] {
			delta[term.col] -= term.scale
		}
	}
	subtract(p.rank)
	for mask != 0 {
		subtract(bits.TrailingZeros32(mask))
		mask &= mask - 1
	}
	for _, col := range live {
		if delta[col] != 0 {
			d.terms = append(d.terms, projectionTerm{uint16(col), delta[col]})
		}
	}
	d.start = append(d.start, uint32(len(d.terms)))
}

// Dictionary entry zero is a gap. Offsets need more than uint16 when
// there are many distinct residuals with several nonzero components.
func (d *repairDictionary) tables(b []int8, w []uint32) {
	putRoundEntry(w, 0, 0)
	for id := 1; id < len(d.start); id++ {
		var val [4]uint16
		for _, term := range d.terms[d.start[id-1]:d.start[id]] {
			t := (*[4]int8)(b[4*int(term.col):])
			for j := range 4 {
				val[j] += uint16(t[j]) * term.scale
			}
		}
		putRoundEntry(w, id, uint64(val[0])|uint64(val[1])<<16|uint64(val[2])<<32|uint64(val[3])<<48)
	}
}

func (p *Repaired) applyResidual(dst []int32, b []int8, w []uint32) {
	if len(p.patch) == 0 {
		return
	}
	p.dict.tables(b, w)
	if p.fast && addResidualNative(dst, w, p.patch) {
		return
	}
	pos := 0
	for _, v := range p.patch {
		pos += int(uint16(v)) + 1
		delta := roundEntry(w, int(v>>16))
		out := (*[4]int32)(dst[4*(pos-1):])
		for j := range 4 {
			// The intermediate output may have wrapped even though
			// the corrected output necessarily fits in int16.
			out[j] = int32(int16(uint16(out[j]) + uint16(delta)))
			delta >>= 16
		}
	}
}
