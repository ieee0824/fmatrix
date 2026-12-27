//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && votesprobe)

package indexpanel

import "fmatrix/internal/coindex"

// VotePlan uses the ordinary interval kernel to multiply a binary
// approximation, followed by every recorded signed residual.
type VotePlan struct {
	base *BitCutPlan
	fix  []uint32 // if present: positive count, positive events, negative events
}

func (p *VotePlan) Bytes() int       { return p.base.Bytes() + 4*len(p.fix) }
func (p *VotePlan) WorkLen4() int    { return p.base.WorkLen4() }
func (p *VotePlan) Corrections() int { return max(0, len(p.fix)-1) }

func PackVotes(a []int8, m, k int, mode coindex.VoteMode) (*VotePlan, error) {
	if k < 8 || k > 128 || k%8 != 0 || m <= 0 || m > 16384 || len(a) != m*k {
		return nil, ErrShape
	}
	var used [16]byte
	packed := make([]byte, m*(k/8))
	for i := range m {
		for g := range k / 8 {
			var v byte
			for h, x := range a[:8] {
				if uint8(x) > 1 {
					return nil, ErrShape
				}
				v |= byte(x) << h
			}
			a = a[8:]
			packed[g*m+i] = v
			used[g] |= v
		}
	}
	var ids [128]byte
	n := 0
	for j := range k {
		if used[j/8]>>(j&7)&1 != 0 {
			ids[n] = byte(j)
			n++
		}
	}
	active := ids[:max(n, 1)]
	plan, ok := coindex.PlanVotes(packed, m, active, mode)
	if !ok {
		return nil, ErrShape
	}
	var fix []uint32
	if plan.Errors > 0 {
		fix = make([]uint32, plan.Errors+1)
	}
	parts, ok := applyVotes(packed, m, active, plan, mode == coindex.VotesFlat4, fix)
	if !ok {
		return nil, ErrShape
	}
	base, err := emitSuffixes(packed, m, k, active, parts)
	if err != nil {
		return nil, err
	}
	return &VotePlan{base, fix}, nil
}

// Materialize the predictions in a private, byte-major copy. All core
// bits are retained, so two classes can never collide after prediction.
// An int16 balance is safe even when all 16384 votes have the same sign.
func applyVotes(packed []byte, m int, ids []byte, plan coindex.VotePlan, flat bool, fix []uint32) (coindex.SuffixPlan, bool) {
	out := coindex.SuffixPlan{Count: plan.Count}
	var keys [16 * 256]byte
	var code []byte
	pos, neg := 1, len(fix)
	for j, p := range plan.Parts[:plan.Count] {
		out.Parts[j] = p.Interval
		if p.Tail == 0 {
			continue
		}
		left, right := p.Start, p.End
		tail := ids[:0]
		if p.Tail > 0 {
			right -= p.Tail
			tail = ids[right:p.End]
		} else {
			left -= p.Tail
			tail = ids[p.Start:left]
		}
		if code == nil {
			code = make([]byte, m)
		}
		// For flat votes a zero code for every row implements the
		// unconditional majority. The final packing still uses the core.
		if !flat && !suffixCodes(packed, m, ids[left:right], keys[:], code, 1, 0, p.Q) {
			return out, false
		}
		before := pos - neg
		for _, g := range tail {
			col := packed[int(g/8)*m:]
			mask := byte(1) << (g & 7)
			var delta [256]int16
			for i, key := range code {
				delta[key] += 2*int16(col[i]>>(g&7)&1) - 1
			}
			for i, key := range code {
				one := col[i]&mask != 0
				if one == (delta[key] > 0) {
					continue
				}
				if pos >= neg {
					return out, false
				}
				event := uint32(i)<<8 | uint32(g)
				if one {
					fix[pos] = event
					pos++
				} else {
					neg--
					fix[neg] = event
				}
				col[i] ^= mask
			}
		}
		if pos-neg-before != p.Errors {
			return out, false
		}
	}
	if len(fix) != 0 {
		if pos != neg {
			return out, false
		}
		fix[0] = uint32(pos - 1)
	}
	return out, true
}

func (p *VotePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.base == nil {
		return ErrShape
	}
	if err := p.base.Mul4(dst, b, w); err != nil {
		return err
	}
	applyVoteFix(dst, b, p.fix)
	return nil
}

func applyVoteFix(dst []int32, b []int8, fix []uint32) {
	if len(fix) == 0 || voteNative(dst, b, fix) {
		return
	}
	for i, x := range fix[1:] {
		row, col := 4*int(x>>8), 4*int(x&127)
		for d := range 4 {
			v := int32(b[col+d])
			if i >= int(fix[0]) {
				v = -v
			}
			dst[row+d] += v
		}
	}
}
