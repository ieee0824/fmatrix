package worddot

import (
	"math"
	"math/bits"
)

// Masks holds signed multiples of selected partial sums. Every panel
// uses at most 4096 uint32 entries, addressed by the low twelve bits
// of an item. Every row has its own cuts within each panel.
type Masks struct {
	m, k, w, group, span int
	ends                 []int32  // cumulative chunk count by panel, then row
	cuts                 []uint32 // high half = -low, low half = number of items
	items                []uint16
}

// PackMasks takes blocks of 1 (direct sparse access), 4 or 8 positions.
// In a longer block, either keep equal values together or choose the
// fewest signed four-bit multiples of binary masks. No digit is rounded.
func PackMasks(a []int8, m, k, w, group int, minimize bool) (*Masks, error) {
	return PackMasksLimit(a, m, k, w, group, minimize, 4096)
}

// PackMasksLimit sets the maximum number of simultaneously addressable
// partial sums. Each entry is either one word or two independent words.
func PackMasksLimit(a []int8, m, k, w, group int, minimize bool, entries int) (*Masks, error) {
	return packLimited(a, m, k, w, group, minimize, entries, nil)
}

func packLimited(a []int8, m, k, w, group int, minimize bool, entries int, memo *recipeCache) (*Masks, error) {
	if PanelLen(w) == 0 {
		return nil, ErrWidth
	}
	if group != 1 && group != 4 && group != 8 || entries < 1 || entries > 4096 ||
		(group > 1 && entries < 1<<group) {
		return nil, ErrLayout
	}
	if !valid(len(a), m, k) {
		return nil, ErrShape
	}
	if k > math.MaxInt32>>(w+6) {
		return nil, ErrRange
	}
	span := entries
	if group != 1 {
		span = group * (entries >> group)
	}
	panels := (k + span - 1) / span
	if m*panels > math.MaxInt32/4 {
		return nil, ErrShape
	}
	s := &Masks{m: m, k: k, w: w, group: group, span: span}
	var t catalog
	if minimize && w == 4 && group > 1 {
		t = newCatalog()
	}
	var codes [256]uint32
	if group == 4 && w < 4 {
		codes = shortCodes(w, minimize)
	}
	scan := func(fill bool) (int, int, error) {
		if memo != nil {
			return s.scanCached(a, t, memo, fill)
		}
		if group == 4 && w < 4 {
			return s.scanShort(a, &codes, fill)
		}
		return s.scan(a, t, minimize, fill)
	}
	total, parts, err := scan(false)
	if err != nil {
		return nil, err
	}
	if 2*int64(total)+4*int64(parts)+4*int64(m*panels) > math.MaxInt32 {
		return nil, ErrShape
	}
	s.ends = make([]int32, m*panels)
	s.cuts = make([]uint32, parts)
	s.items = make([]uint16, total)
	_, _, err = scan(true)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Masks) Bytes() int { return 4*len(s.ends) + 4*len(s.cuts) + 2*len(s.items) }

// Counts gives the number of table references and extractions per
// column pair. An odd last column uses the same list.
func (s *Masks) Counts() (int, int) { return len(s.items), len(s.cuts) }

func (s *Masks) WorkLen() int {
	if s == nil || s.m == 0 {
		return 0
	}
	if s.group == 1 {
		return min(s.span, s.k)
	}
	return ((min(s.span, s.k) + s.group - 1) / s.group) << s.group
}

type chunk struct{ count, mass, bias int }

func (s *Masks) closeChunk(c chunk, p int, fill bool) int {
	if c.count == 0 {
		return p
	}
	if fill {
		s.cuts[p] = uint32(c.count) | uint32(c.bias)<<16
	}
	return p + 1
}

func (s *Masks) scan(a []int8, t catalog, minimize, fill bool) (int, int, error) {
	if s.group == 1 {
		return s.scanDirect(a, fill)
	}
	k, m, g := s.k, s.m, s.group
	// A four-position block advances by 16 slots, an eight-position
	// block by 256. Avoid the ARM software division in every block.
	spacing := uint16(4)
	if g == 8 {
		spacing = 32
	}
	limit := int8(1 << (s.w - 1))
	invalid := uint32(256-(1<<s.w)) * 0x01010101
	var at, parts, index int
	for start := 0; start < k; start += s.span {
		end := min(start+s.span, k)
		for i := range m {
			row := a[i*k+start : i*k+end]
			var cut chunk
			for pos := 0; pos < len(row); pos += g {
				block := row[pos:min(pos+g, len(row))]
				var mass, positive int
				var set uint16
				if len(block) == g {
					z := quad(block)
					var y uint32
					if g == 8 {
						y = quad(block[4:])
					}
					if z|y == 0 {
						continue
					}
					if !fill && ((z^z<<1)|(y^y<<1))&invalid != 0 {
						return 0, 0, ErrValue
					}
					mass, positive, set = quadStats(z)
					if y != 0 {
						h, p, u := quadStats(y)
						mass += h
						positive += p
						set |= u
					}
				} else {
					for _, v := range block {
						if !fill && (v < -limit || v >= limit) {
							return 0, 0, ErrValue
						}
						set |= digitMask(v)
						positive += max(0, int(v))
						mass += max(-int(v), int(v))
					}
				}
				if mass == 0 {
					continue
				}
				if cut.mass+mass > 257 {
					parts = s.closeChunk(cut, parts, fill)
					cut = chunk{}
				}
				cut.mass += mass
				cut.bias += 127*mass + positive
				var count int
				if minimize {
					code := t.recipe(set)
					count = termCount(code)
					if fill {
						emitBasis(s.items[at:at+count], block, uint16(pos)*spacing, code)
					}
				} else {
					count = bits.OnesCount16(set)
					if fill {
						emitDistinct(s.items[at:at+count], block, uint16(pos)*spacing, set)
					}
				}
				at += count
				cut.count += count
			}
			parts = s.closeChunk(cut, parts, fill)
			if fill {
				s.ends[index] = int32(parts)
			}
			index++
		}
	}
	return at, parts, nil
}

// No carry can cross a byte boundary while taking each magnitude.
// The four magnitudes sum to at most 32, so multiplication by a
// repeated 1 sums them in the most significant byte.
func quadStats(z uint32) (mass, positive int, set uint16) {
	const ones = 0x01010101
	sign := (z >> 7) & ones
	neg := sign * 255
	abs := (z ^ neg) + sign
	mass = int((abs * ones) >> 24)
	positive = int(((z &^ neg) * ones) >> 24)
	u := uint32(1)<<(z&15) | uint32(1)<<(z>>8&15) | uint32(1)<<(z>>16&15) | uint32(1)<<(z>>24&15)
	return mass, positive, uint16(u >> 1)
}

func (s *Masks) scanDirect(a []int8, fill bool) (int, int, error) {
	limit := int8(1 << (s.w - 1))
	var at, parts, index int
	for start := 0; start < s.k; start += s.span {
		end := min(start+s.span, s.k)
		for i := range s.m {
			var cut chunk
			for pos, v := range a[i*s.k+start : i*s.k+end] {
				if v == 0 {
					continue
				}
				if !fill && (v < -limit || v >= limit) {
					return 0, 0, ErrValue
				}
				weight := max(int(v), -int(v))
				if cut.mass+weight > 257 {
					parts = s.closeChunk(cut, parts, fill)
					cut = chunk{}
				}
				if fill {
					s.items[at] = uint16(v)<<12 | uint16(pos)
				}
				at++
				cut.count++
				cut.mass += weight
				cut.bias += 127*weight + max(int(v), 0)
			}
			parts = s.closeChunk(cut, parts, fill)
			if fill {
				s.ends[index] = int32(parts)
			}
			index++
		}
	}
	return at, parts, nil
}

func emitDistinct(dst []uint16, src []int8, offset, set uint16) {
	var masks [16]uint16
	for j, v := range src {
		masks[uint8(v)&15] |= 1 << j
	}
	for i := 0; set != 0; i++ {
		label := bits.TrailingZeros16(set) + 1
		dst[i] = uint16(label)<<12 | offset | masks[label]
		set &= set - 1
	}
}
