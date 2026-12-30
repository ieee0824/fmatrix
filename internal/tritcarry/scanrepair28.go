package tritcarry

import "math/bits"

// ScanRepair28 constructs the same event stream as CheckRepair28. The
// first 128 events are retained on the stack. Only when they overflow do
// we rescan, starting at the first event that could not be kept.
func (p *WidePlan) ScanRepair28(maxExtra int) (Repair28, error) {
	if p == nil || p.core == nil || p.code != Lookup28 || maxExtra < 0 {
		return Repair28{}, ErrShape
	}
	v := Repair28{lookup: *p, fallback: true}
	q := p.core
	if p.overlap || q.m > 8192 || q.m < 10 {
		return v, nil
	}
	var prefix [128]uint32
	limit := maxExtra / 4
	count, resume := repair28Collect(q.data, q.k, 0, prefix[:], limit)
	if count > limit {
		return v, nil
	}
	v.fallback = false
	if count > 0 {
		v.events = make([]uint32, count)
		n := copy(v.events, prefix[:])
		if n < count {
			repair28Collect(q.data, q.k, resume, v.events[n:], count-n)
		}
	}
	return v, nil
}

// The lookup payload contains only the full 10-row groups. Each group
// has 2*k bytes, a multiple of 64. Bits advance in original byte order.
// No variable-sized temporary or cap-sized allocation is needed.
func repair28Collect(z []int8, k, from int, out []uint32, limit int) (count, resume int) {
	var masks [128]uint64
	for base := from &^ 63; base < len(z); base += 64 * len(masks) {
		n := min(len(masks), (len(z)-base)/64)
		batch := masks[:n]
		repair28Masks(z[base:base+n*64], batch)
		if base < from {
			batch[0] &= ^uint64(0) << uint(from-base)
		}
		for block, flags := range batch {
			if flags == 0 {
				continue
			}
			if count > len(out) {
				count += bits.OnesCount64(flags)
				if count > limit {
					return
				}
				continue
			}
			for flags != 0 {
				if count >= limit {
					return count + 1, resume
				}
				pos := base + 64*block + bits.TrailingZeros64(flags)
				if count == len(out) {
					resume = pos
					count += bits.OnesCount64(flags)
					break
				}
				group := pos / (2 * k)
				offset := pos - 2*k*group
				row := 10*group + ((offset >> 3) & 1)
				col := 8*(offset>>4) + (offset & 7)
				out[count] = uint32(col)<<16 | uint32(row)<<3 | uint32(repairClass[byte(z[pos])]-1)
				count++
				flags &= flags - 1
			}
			if count > limit {
				return
			}
		}
	}
	return
}
