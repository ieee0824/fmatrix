package lowbit

import "errors"

// ErrBalance indicates that a packed pair 16*h+l would be below -128.
var ErrBalance = errors.New("lowbit: balanced pair needs more than eight signed bits")

// Balance returns a copy using signed lower digits. With this encoding
// MulVec needs no vector sums. For signed four-bit h,l it is available
// exactly when no stored pair (including padding) has h=-8 and l<0.
// In particular it always works for weights in [-7,7].
// The source is unchanged. Entropy words or index codes are shared,
// with a new decoder table and, if necessary, new literal bytes.
func (s *ScaledLeft) Balance() (*ScaledLeft, error) {
	if s.layout.width != 4 {
		return nil, ErrWidth
	}
	if s.balanced {
		return s, nil
	}
	out := *s
	out.balanced = true
	if s.entropy != nil {
		e := *s.entropy
		e.table = new(ansTable)
		for i, entry := range s.entropy.table {
			v := int8(entry)
			if v < -120 {
				return nil, ErrBalance
			}
			e.table[i] = entry&^255 | uint32(uint8(v-8))
		}
		out.entropy = &e
		return &out, nil
	}
	if s.index != nil {
		p := *s.index
		out.index = &p
		if p.bits != 8 {
			first, tail := 0, 0
			if len(p.literal) > 0 {
				// Escapes must still yield zero from the direct table.
				tail = literalGuard
				if !p.local {
					first = 1
				}
			}
			p.table = balanceBytes(p.table, first, 0)
			if p.table == nil {
				return nil, ErrBalance
			}
			if tail > 0 {
				head := 0
				if p.local {
					tail = p.LocalTable()
					head = literalGuard - tail
				}
				p.literal = balanceBytes(p.literal, head, tail)
				if p.literal == nil {
					return nil, ErrBalance
				}
			}
			return &out, nil
		}
	}
	out.layout.data = balanceBytes(s.layout.data, 0, 0)
	if out.layout.data == nil {
		return nil, ErrBalance
	}
	if out.index != nil {
		out.index.layout.data = out.layout.data
	}
	return &out, nil
}

func balanceBytes(in []int8, first, tail int) []int8 {
	out := make([]int8, len(in))
	for i, v := range in[first : len(in)-tail] {
		if v < -120 {
			return nil
		}
		out[first+i] = v - 8
	}
	return out
}

// Addition must be wider than the byte. A signed rounding shift
// recovers h even at the tie l=-8. Accumulate modulo 2^32.
func balancedDot(data, x []int8, start int) (out [8]int32) {
	for t := start; t < start+len(x); {
		a := data[t/16*64:][:64]
		off := t % 16
		n := min(16-off, len(x)-(t-start))
		for j, v := range x[t-start : t-start+n] {
			z := int32(v)
			for r := range 4 {
				p := int32(a[16*r+off+j])
				out[r] += ((p + 8) >> 4) * z
				out[4+r] += p * z
			}
		}
		t += n
	}
	for i := range 4 {
		out[i+4] -= out[i] << 4
	}
	return
}
