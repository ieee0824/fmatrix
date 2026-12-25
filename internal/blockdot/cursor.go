//go:build armprobe || chainbench

package blockdot

// Cursor4 reads references and literal positions from one halfword
// stream. The header still distinguishes the two ranges, so neither
// input coordinates nor dictionary IDs lose their top bit.
type Cursor4 struct{ table Cut4 }

// NewCursor4 preserves every original header and the table build order.
// Only the mixed case needs a new allocation for the index stream. The
// other arrays may be shared with the immutable input plan.
func NewCursor4(p *Share4) *Cursor4 {
	if p == nil {
		return nil
	}
	q := p.table
	switch {
	case len(q.refs) == 0:
		q.refs = p.direct
	case len(p.direct) > 0:
		stream := make([]uint16, len(q.refs)+len(p.direct))
		i, j := 0, 0
		for _, h := range q.headers {
			r, u := int(h>>20&2047), int(h>>8&4095)
			copy(stream[i+j:], q.refs[i:i+r])
			i += r
			copy(stream[i+j:], p.direct[j:j+u])
			j += u
		}
		if i != len(q.refs) || j != len(p.direct) {
			panic("blockdot: unconsumed indices")
		}
		q.refs = stream
	}
	return &Cursor4{q}
}

// PreferRegisterA32 compares two A32 loops over this same cursor.
// Saving the end-pointer store and reloads yields 1+h instructions.
// Each short direct loop saves two, each long header costs five.
// The result also guarantees fewer data bytes than the merged cursor
// when true. It is a prediction for this kernel, not a wall-clock rule.
func (p *Cursor4) PreferRegisterA32() bool {
	gain := 1 + len(p.table.headers)
	for _, h := range p.table.headers {
		if u := h >> 8 & 4095; u >= 256 {
			gain -= 5
		} else if u > 0 {
			gain += 2
		}
	}
	return gain >= 0
}

func (p *Cursor4) Bytes() int    { return p.table.Bytes() }
func (p *Cursor4) WorkLen4() int { return p.table.WorkLen4() }

func (p *Cursor4) MulGo4(dst []int32, b []int8, w []uint32) error {
	if p == nil || !p.table.valid(dst, b, w) {
		return ErrShape
	}
	return applyShareGo(&p.table, nil, true, dst, b, w)
}
