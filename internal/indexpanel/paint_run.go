//go:build !armprobe || paintprobe

package indexpanel

import "encoding/binary"

// Mul4 multiplies by a k-by-4 signed byte matrix. Work holds the raw
// and corrected columns, each as four int16 lanes in two uint32s.
func (p *PaintPlan) Mul4(dst []int32, b []int8, work []uint32) error {
	return p.mulPaint(dst, b, work, true)
}

// MulGo4 uses the portable implementation even on machines with a kernel.
func (p *PaintPlan) MulGo4(dst []int32, b []int8, work []uint32) error {
	return p.mulPaint(dst, b, work, false)
}

func (p *PaintPlan) mulPaint(dst []int32, b []int8, work []uint32, native bool) error {
	// Compare in rows so a large m cannot wrap 4*m on 32-bit targets.
	if p == nil || p.m <= 0 || len(dst)%4 != 0 || len(dst)/4 != p.m ||
		len(b) != 4*p.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	if native && p.nativePaint(dst, b, work) {
		return nil
	}
	p.buildPaint(b, work)
	rows := p.rows
	if !p.compact {
		for len(rows) != 0 {
			paintWrite(dst, work, int(rows[0]), int(rows[1]))
			rows, dst = rows[2:], dst[4:]
		}
		return nil
	}
	// Two little-endian 12-bit codes share their middle byte. A final
	// unpaired row occupies exactly two bytes and needs no padding.
	for len(dst) >= 8 {
		p.paintCompactRow(dst, work, binary.LittleEndian.Uint16(rows))
		p.paintCompactRow(dst[4:], work, binary.LittleEndian.Uint16(rows[1:])>>4)
		rows, dst = rows[3:], dst[8:]
	}
	if len(dst) != 0 {
		p.paintCompactRow(dst, work, binary.LittleEndian.Uint16(rows))
	}
	return nil
}

func paintPack(x, y int16) uint32 {
	return uint32(uint16(x)) | uint32(uint16(y))<<16
}

func (p *PaintPlan) buildPaint(b []int8, work []uint32) {
	n := p.left + p.right
	for i := range n {
		x := (*[4]int8)(b[i*4:])
		work[2*i] = paintPack(int16(x[0]), int16(x[1]))
		work[2*i+1] = paintPack(int16(x[2]), int16(x[3]))
	}
	// Until every child has consumed its parent's correction, leave
	// the dedicated column out of the corrected slots. Each correction
	// is an alternating sum along a simple path. Including the dedicated
	// column gives at most 128 terms of magnitude <=128 per lane.
	for pass := range 2 {
		l, r := n, n+p.active
		for tree := p.tree; len(tree) != 0; tree = tree[3:] {
			v := int(tree[0])
			at := r
			if v < p.left {
				at = l
				l++
			} else {
				r++
			}
			if pass == 0 {
				parent, t := int(tree[1]), int(tree[2])
				for j := range 2 {
					var d uint32
					if parent != 255 {
						d = work[2*parent+j]
					}
					x := 4*t + 2*j
					work[2*at+j] = paintPack(int16(b[x])-int16(d), int16(b[x+1])-int16(d>>16))
				}
			} else {
				for j := range 2 {
					d, x := work[2*at+j], work[2*v+j]
					work[2*at+j] = paintPack(int16(d)+int16(x), int16(d>>16)+int16(x>>16))
				}
			}
		}
	}
}

func (p *PaintPlan) paintCompactRow(dst []int32, work []uint32, code uint16) {
	i, j := int(code&63), int(code>>6&63)
	if j < p.right {
		paintWrite(dst, work, i, p.left+j)
	} else {
		// Here i is the traversal number of the corrected left slot.
		paintWrite(dst, work, p.left+p.right+i, int(p.lookup[i*p.degree+j-p.right]))
	}
}

func paintWrite(dst []int32, work []uint32, i, j int) {
	x, y := (*[2]uint32)(work[2*i:]), (*[2]uint32)(work[2*j:])
	// Load each word before the first store. The ARMv6 compiler
	// otherwise reloads the word for the high half after dst changes.
	a, b, c, d := x[0], y[0], x[1], y[1]
	out := (*[4]int32)(dst)
	out[0] = int32(int16(a)) + int32(int16(b))
	out[1] = (int32(a) >> 16) + (int32(b) >> 16)
	out[2] = int32(int16(c)) + int32(int16(d))
	out[3] = (int32(c) >> 16) + (int32(d) >> 16)
}
