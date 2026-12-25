//go:build armprobe || chainbench

package blockdot

// Octets4 is private to the cross-architecture experiment. It uses
// unmodified LocalChain cuts. The fixed-width modes keep the final
// 0..7 records of each row segment in their original word format.
type Octets4 struct {
	p                     *Patch4
	mode, records, groups int
}

const (
	Words4 = iota
	Words8
	Index16
	Index12
)

func PackOctets4(src []int8, m, k, mode int) (*Octets4, error) {
	if mode < Words4 || mode > RightPaired8 {
		return nil, ErrShape
	}
	if mode >= FrameFour {
		return prepareFrameStream(src, m, k, mode)
	}
	p, err := PackChain4(src, m, k, false, false)
	if err != nil {
		return nil, err
	}
	q := &Octets4{p: p, mode: mode, records: len(p.sparse)}
	q.groups = octetGroups(p)
	if mode == Index12 || mode == Index16 {
		packOctets(p, q.groups, mode == Index12)
	}
	return q, nil
}

func (q *Octets4) Bytes() int    { return q.p.Bytes() }
func (q *Octets4) WorkLen4() int { return q.p.WorkLen4() }
func (q *Octets4) Records() int  { return q.records }

// Groups counts full octets, saved quartets for frames, or the number
// of leading eligible octets for the split-prefix modes.
func (q *Octets4) Groups() int { return q.groups }

// A compact endianness-independent cross-check of the encoded words.
// The output of every product is checked separately and in full.
func (q *Octets4) Checksum() uint32 {
	h := uint32(2166136261)
	for _, x := range q.p.sparse {
		h = (h ^ x) * 16777619
	}
	return h
}

// Advance over one segment, skipping continuation words as well as
// the count of the exceptions outside a dense range.
func nextCount(d uint32, extra []uint32) (int, []uint32) {
	if d&denseFlag == 0 {
		return int(d), extra
	}
	n := 0
	if d&mixedFlag != 0 {
		n, extra = int(extra[0]), extra[1:]
	}
	for d&1 != 0 {
		d, extra = extra[0], extra[1:]
	}
	return n, extra
}

func octetGroups(p *Patch4) int {
	extra := p.outside
	sum := 0
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		sum += n / 8
	}
	return sum
}

func packOctets(p *Patch4, groups int, narrow bool) {
	in, extra := p.sparse, p.outside
	dst := p.sparse
	if narrow && groups != 0 {
		dst = make([]uint32, len(in)-groups)
	}
	out := dst
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		for ; n >= 8; n -= 8 {
			x := [8]uint32(in[:8])
			in = in[8:]
			for i := range 4 {
				out[i] = x[2*i]&65535 | x[2*i+1]<<16
			}
			if narrow {
				// Three 32-bit words hold eight unsigned 12-bit fields.
				// Fields 2 and 5 straddle word boundaries.
				a, b, c, e := x[0]>>20, x[1]>>20, x[2]>>20, x[3]>>20
				f, g, h, j := x[4]>>20, x[5]>>20, x[6]>>20, x[7]>>20
				out[4] = a | b<<12 | c<<24
				out[5] = c>>8 | e<<4 | f<<16 | g<<28
				out[6] = g>>4 | h<<8 | j<<20
				out = out[7:]
			} else {
				for i := range 4 {
					out[4+i] = x[2*i]>>20 | (x[2*i+1]>>20)<<16
				}
				out = out[8:]
			}
		}
		copy(out[:n], in[:n])
		in, out = in[n:], out[n:]
	}
	if len(in)+len(out)+len(extra) != 0 {
		panic("blockdot: inconsistent octet size")
	}
	p.sparse = dst
}
