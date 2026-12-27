//go:build !armprobe || usedprobe

package indexpanel

import "math/bits"

// An arc starts at a selected point. Split its remaining 23 bits as
// 8/8/7 and count how the 8 omitted points are distributed. Each
// triple of counts gets a mixed-radix interval of ranks.
type arcGroup struct {
	invA, invAB uint32
	start32     uint16
	na, nb, nc  byte
	oa, ob, oc  byte
}

type arcIndex struct {
	page   [480]uint16
	groups [44]arcGroup
	eight  [256]byte
	seven  [128]byte
}

// Temporary inverse maps. Only arcIndex survives left conversion.
type arcEncoder struct {
	group [9][9]byte
	eight [256]byte
	seven [128]byte
}

func arcMasks(fwd, rev []byte) (off, n [9]int) {
	pos := 0
	for k := range 9 {
		off[k] = pos
		for x := range len(fwd) {
			if bits.OnesCount8(byte(x)) != k {
				continue
			}
			fwd[pos] = byte(x)
			rev[x] = byte(n[k])
			n[k]++
			pos++
		}
	}
	return
}

// 44 groups, padded to multiples of 32. Interleaving the short
// groups with long ones gives at most two cuts per 1024-rank page.
func (d *arcIndex) init(e *arcEncoder) int {
	o, n := arcMasks(d.eight[:], e.eight[:])
	t, u := arcMasks(d.seven[:], e.seven[:])
	a, b, total := 0, 1, 0
	inv := func(x int) uint32 { return uint32(((1 << 30) + x - 1) / x) }
	for i := range 9 {
		for j := range 9 - i {
			k := 8 - i - j
			if k == 8 {
				continue
			}
			size := (n[i]*n[j]*u[k] + 31) &^ 31
			at := a
			if size < 1024 {
				at = b
				b += 2
			} else if a < 30 {
				a += 2
			} else {
				a++
			}
			d.groups[at] = arcGroup{inv(n[i]), inv(n[i] * n[j]), uint16(size >> 5), byte(n[i]), byte(n[j]), byte(u[k]), byte(o[i]), byte(o[j]), byte(t[k])}
			e.group[i][j] = byte(at)
		}
	}
	for i := range d.groups {
		g := &d.groups[i]
		width := int(g.start32)
		g.start32 = uint16(total)
		total += width
	}
	first := 0
	for i := range d.page {
		for first+1 < len(d.groups) && int(d.groups[first+1].start32) <= i*32 {
			first++
		}
		p := first
		for j := range 2 {
			end := 31
			if v := first + j + 1; v < len(d.groups) {
				end = min(end, int(d.groups[v].start32)-32*i-1)
			}
			p |= end << (6 + 5*j)
		}
		d.page[i] = uint16(p)
	}
	return total * 32
}

func (e *arcEncoder) rank(d *arcIndex, mask uint32) uint32 {
	m := (mask ^ 0xffffff) >> 1
	x, y, z := byte(m), byte(m>>8), byte(m>>16)
	g := d.groups[e.group[bits.OnesCount8(x)][bits.OnesCount8(y)]]
	return uint32(g.start32)<<5 + uint32(e.eight[x]) + uint32(g.na)*(uint32(e.eight[y])+uint32(g.nb)*uint32(e.seven[z]))
}

// The stream is private and is produced by rank. Products need not
// check the padding codes. All valid ranks have a high digit < 15.
func (d *arcIndex) mask(r uint32) uint32 {
	p := d.page[r>>10]
	slot := uint16((r >> 5) & 31)
	j := p & 63
	if slot > (p>>6)&31 {
		j++
	}
	if slot > (p >> 11) {
		j++
	}
	g := d.groups[j]
	q := r - uint32(g.start32)<<5
	x := uint32((uint64(q) * uint64(g.invA)) >> 30)
	y := uint32((uint64(q) * uint64(g.invAB)) >> 30)
	a := d.eight[uint32(g.oa)+q-x*uint32(g.na)]
	b := d.eight[uint32(g.ob)+x-y*uint32(g.nb)]
	c := d.seven[uint32(g.oc)+y]
	return 0xffffff ^ (uint32(a)<<1 | uint32(b)<<9 | uint32(c)<<17)
}
