package lowbit

type indexCursor struct {
	bits         int
	table        []int8
	code         []byte
	literal      []int8
	local        bool
	originalScan bool
}

func (p *IndexedLeft) cursor() indexCursor {
	return indexCursor{p.bits, p.table, p.code, p.literal, p.local, p.originalScan}
}

// Full blocks consist of eight code vectors, each containing sixteen
// lanes. The literal stream follows output order, not the packed lanes.
func (d *indexCursor) decodeGo(out []int8) {
	b := d.bits
	mask := uint64(1<<b) - 1
	for len(out) > 0 {
		lanes := min(16, len(out)/8)
		block := out[:lanes*8]
		for i := range lanes {
			var v uint64
			for j := range b {
				v |= uint64(d.code[j*lanes+i]) << uint(j*8)
			}
			for j := range 8 {
				block[j*lanes+i] = int8(v & mask)
				v >>= uint(b)
			}
		}
		if d.local {
			d.lookupBlocks(block)
		} else if d.literal != nil {
			for i, c := range block {
				if c == 0 {
					block[i] = d.literal[0]
					d.literal = d.literal[1:]
				} else {
					block[i] = d.table[c]
				}
			}
		} else {
			for i, c := range block {
				block[i] = d.table[c]
			}
		}
		d.code = d.code[lanes*b:]
		out = out[lanes*8:]
	}
}

// Mul decodes one or more complete strips per panel into work and
// writes c. No output is modified if a check fails.
func (p *IndexedLeft) Mul(c []int32, b *Right, work []int8) error {
	if p.bits == 8 {
		return p.layout.Mul(c, b)
	}
	d := p.cursor()
	if err := p.layout.panels(c, b, work, p.WorkBytes(), d.decode); err != nil {
		return err
	}
	p.restore(c, b.n)
	return nil
}

// MulVec accepts an unpadded signed byte vector. The work slice must
// not overlap x. As in Mul, all intermediate arithmetic is integral.
func (p *IndexedLeft) MulVec(c []int32, x, work []int8) error {
	l := &p.layout
	if l.m == 0 || len(x) != l.k || len(c) != l.m {
		return ErrShape
	}
	var sum [1]int32
	if l.width != 8 {
		sum[0] = vectorSum(x)
	}
	b := Right{k: l.k, n: 1, width: 8, pitch: l.k, data: x, sum: sum[:]}
	return p.Mul(c, &b, work)
}
