//go:build armprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && !zeroprobe

package indexpanel

import "encoding/binary"

// Audit23 is only linked into the QEMU counter guest. Include the actual
// headers, all literal indices and the tail in a 32-bit consistency check.
func (p *Switch23Plan) Audit23() (uint32, uint32, uint32) {
	hash := uint32(2166136261)
	for _, v := range p.code {
		hash = (hash ^ uint32(v)) * 16777619
	}
	var runs, body uint32
	for c := p.code; len(c) >= 12; {
		h := binary.LittleEndian.Uint32(c)
		n, w := h>>2&runLimit, h>>17
		switch h & 3 {
		case runE:
			body += 74 * n
		case runP:
			body += 90 * n
		case runB:
			body += 76*n + 23*w
		}
		runs++
		c = c[4+n*8+w*4:]
	}
	return hash, runs, body
}
