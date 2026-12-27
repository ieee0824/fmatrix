//go:build !armprobe

package indexpanel

// RoundedMode controls only the representation of the half tables,
// their signs and the row scan. The right operand always has four lanes.
type RoundedMode uint8

const (
	Linear8 RoundedMode = iota // signed scalar linear combination
	Round8                     // independent rounding multiplies
	RDM8                       // also accumulate while rounding if supported
	Twin8                      // share one coefficient load across two rows
	Ring8                      // let consecutive sign vectors overlap
)

type Rounded struct {
	mask  *Union
	coeff []int16
	mode  RoundedMode
}

// Bytes counts all persistently stored data, including the coefficient
// table owned by this plan. Temporary reverse maps are not retained.
func (p *Rounded) Bytes() int { return p.mask.Bytes() + 2*len(p.coeff) }
func (p *Rounded) WorkLen4() int {
	// One 8-byte entry for every half-mask, including the empty subset.
	n, g := len(p.mask.positions), p.mask.groups
	return (g + n%g) << (n / g)
}

// nestedSigns starts with a binary cycle of order s (one row).
// Remove the already traversed edges from the order-2s graph. Its
// remaining Euler trail completes all pairs without disturbing the
// first 2^s windows. The sign of the first group is the high bit.
func nestedSigns(s int, one *[16]byte, two *[256]byte) []int16 {
	small := [5]string{2: "0011", 3: "00010111", 4: "0000100110101111"}[s]
	order, count := 2*s, 1<<(2*s)
	var used [256]bool
	var digits [264]byte
	length := len(small) + s - 1
	mask := (count >> 1) - 1
	v := 0
	for i := 0; i < length; i++ {
		b := small[i%len(small)] - '0'
		digits[i] = b
		edge := 2*v + int(b)
		if i >= order-1 {
			used[edge] = true
		}
		v = edge & mask
	}
	// Backtracking produces the missing suffix in reverse order.
	var stack [257]byte
	stack[0] = byte(v)
	depth, end := 1, count+order-1
	for depth > 0 {
		v = int(stack[depth-1])
		edge := 2 * v
		if used[edge] {
			edge++
		}
		if used[edge] {
			depth--
			if depth > 0 {
				end--
				digits[end] = byte(v & 1)
			}
			continue
		}
		used[edge] = true
		stack[depth] = byte(edge & mask)
		depth++
	}
	if end != length {
		panic("non-Eulerian coefficient sequence")
	}
	span := 8
	if s == 2 {
		span = 4
	}
	coeff := make([]int16, count+span-1)
	for i := range coeff {
		coeff[i] = 16384
		if digits[i%count] != 0 {
			coeff[i] = -16384
		}
	}
	for i := range count {
		a, b := 0, 0
		for j := range s {
			a = 2*a + int(digits[(i+j)%count])
			b = 2*b + int(digits[(i+s+j)%count])
		}
		if i < 1<<s {
			one[a] = byte(i)
		}
		two[a|b<<s] = byte(i)
	}
	return coeff
}

func signCoefficients(s int, pairs bool) []int16 {
	bits, stride := s, 4
	if pairs {
		bits *= 2
		if s > 2 {
			stride = 8
		}
	}
	coeff := make([]int16, (1<<bits)*stride)
	for i := range 1 << bits {
		for j := range bits {
			// Within each row the coefficient for group 0 comes first.
			b := (j/s)*s + s - 1 - j%s
			coeff[i*stride+j] = 16384
			if i>>b&1 != 0 {
				coeff[i*stride+j] = -16384
			}
		}
	}
	return coeff
}

// PackRounded takes a fixed number of selections per row. The last
// bit of the last group is the omitted anchor. Bits of other groups
// are packed with their signs together at the high end of the word.
func PackRounded(cols []byte, m, k, d, g int, mode RoundedMode) (*Rounded, error) {
	if mode > Ring8 || d != 16 {
		return nil, ErrShape
	}
	src, err := PackPivot(cols, m, k, d, g, Half6)
	if err != nil {
		return nil, err
	}
	u := src.mask
	n := len(u.positions)
	if n != 28 && n != 32 {
		return nil, ErrShape
	}
	p := &Rounded{mask: u, mode: mode}
	s := g - 1
	var one [16]byte
	var two [256]byte
	switch mode {
	case Ring8:
		p.coeff = nestedSigns(s, &one, &two)
	case Round8, RDM8, Twin8:
		p.coeff = signCoefficients(s, mode == Twin8)
	}
	var offsets, kept [5]int
	var low [5]uint32
	bit := 0
	for j := range g {
		width := (n + j) / g
		offsets[j] = bit
		kept[j] = bit - j
		low[j] = 1<<(width-1) - 1
		bit += width
	}
	var saved, indexFirst uint32
	for i, word := range u.words {
		var index, signs uint32
		for j := range g {
			field := word >> offsets[j]
			index |= (field & low[j]) << kept[j]
			if j < s {
				signs = (signs << 1) | (word >> (offsets[j+1] - 1) & 1)
			}
		}
		if mode < Twin8 || i == m-1 && m%2 != 0 {
			if mode == Ring8 {
				signs = uint32(one[signs])
			}
			u.words[i] = index | signs<<(32-s)
			if i == m-1 {
				u.words[i] |= 1 << (31 - s)
			}
			continue
		}
		if i&1 == 0 {
			saved, indexFirst = signs, index
			continue
		}
		combined := saved | signs<<s
		if mode == Ring8 {
			combined = uint32(two[combined])
		}
		z := uint64(indexFirst) | uint64(index)<<(n-g) | uint64(combined)<<(64-2*s)
		// Keep bit 63-2s zero so the shift supplies a byte offset
		// in the unaligned, overlapping table. No sentinel row.
		if i == m/2*2-1 {
			z |= 1 << (62 - 2*s)
		}
		u.words[i-1], u.words[i] = uint32(z), uint32(z>>32)
	}
	return p, nil
}
