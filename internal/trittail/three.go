package trittail

// WorkLen3 counts uint32 words. Three columns use the same table stride
// as four, so one reusable buffer works for all four output widths.
func (p *Plan) WorkLen3() int { return p.WorkLen4() }

// Mul3 overwrites m consecutive triples. The input contains k consecutive
// triples of signed bytes. No aliases among dst, b and w are allowed.
func (p *Plan) Mul3(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 3*p.m || len(b) != 3*p.k || len(w) < p.WorkLen3() {
		return ErrShape
	}
	if !p.nativeThree(dst, b, w[:p.WorkLen3()]) {
		p.portableThree(dst, b, w[:p.WorkLen3()])
	}
	return nil
}

func (p *Plan) scalarThree(dst []int32, b []int8) {
	for i := range p.m {
		row := p.data[i*p.groups : (i+1)*p.groups]
		var x, y, z int32
		for j := range p.k {
			c := int32(int8(row[j>>2]<<(6-2*(j&3))) >> 6)
			x += c * int32(b[3*j])
			y += c * int32(b[3*j+1])
			z += c * int32(b[3*j+2])
		}
		dst[3*i], dst[3*i+1], dst[3*i+2] = x, y, z
	}
}

func (p *Plan) portableThree(dst []int32, b []int8, w []uint32) {
	if p.mode == direct {
		p.scalarThree(dst, b)
		return
	}
	// Reuse the four-lane builder in chunks. The fourth digit stays zero.
	var buf [4 * 127]int8
	for j := range p.k {
		buf[4*j], buf[4*j+1], buf[4*j+2] = b[3*j], b[3*j+1], b[3*j+2]
	}
	prev := dst[p.m:]
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		p.build(w, buf[:4*p.k], start, n, mixed)
		at := p.m * start
		for i := range p.m {
			z := p.fetch(w, p.data[at:at+n], mixed)
			at += n
			if start != 0 {
				z += uint64(uint32(prev[2*i])) | uint64(uint32(prev[2*i+1]))<<32
			}
			if start+n == p.groups {
				z += 0x400040004000
				dst[3*i] = int32(uint16(z)) - 16384
				dst[3*i+1] = int32(uint16(z>>16)) - 16384
				dst[3*i+2] = int32(uint16(z>>32)) - 16384
			} else {
				prev[2*i], prev[2*i+1] = int32(z), int32(z>>32)
			}
		}
		start += n
	}
}
