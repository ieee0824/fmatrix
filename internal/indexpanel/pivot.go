//go:build !armprobe || pivotprobe

package indexpanel

import "math/bits"

// PivotMode selects a layout for the same difference-based product.
// Each table includes its seed, so the scan reads exactly one entry per
// group. No additional right-hand-side row or constant is needed.
type PivotMode uint8

const (
	Pivot8 PivotMode = iota // four int16 lanes
	Pivot6                  // four radix-4096 digits in 48 bits
	Half6                   // also share complements in all but the last group
)

type Pivot struct {
	mask   *Union
	degree int
	mode   PivotMode
	fast   bool
}

// PackPivot replaces every selected B[j] by B[j]-B[a], using the last
// active column a. Every row has degree d, so d*B[a] is constant and
// the bit for a has become irrelevant. Accept 1..16 selections per row,
// 3..5 groups, and between twice the group count and 32 active columns.
func PackPivot(cols []byte, m, k, d, groups int, mode PivotMode) (*Pivot, error) {
	if d > 16 || mode > Half6 {
		return nil, ErrShape
	}
	p, err := PackUnion(cols, m, k, d, groups)
	if err != nil || len(p.positions) < 2*groups {
		return nil, ErrShape
	}
	return pivotFromMask(p, d, mode), nil
}
func pivotFromMask(p *Union, d int, mode PivotMode) *Pivot {
	groups := p.groups
	n := len(p.positions)
	keep := uint32(1)<<(n-1) - 1
	for i, word := range p.words {
		word &= keep
		if mode == Half6 {
			at := 0
			for j := 0; j < groups-1; j++ {
				width := (n + j) / groups
				// Retain the high bit as the sign. Read the lower
				// bits of the complement in the negative case.
				sign := (word >> (at + width - 1)) & 1
				word ^= ((-sign) & ((1 << (width - 1)) - 1)) << at
				at += width
			}
		}
		p.words[i] = word
	}
	return &Pivot{mask: p, degree: d, mode: mode}
}

// PackNativeDigits uses the same bytes as PackPivot, requesting an
// optimized 48-bit scan on arm64. Other targets reuse the exact Go scan.
func PackNativeDigits(cols []byte, m, k, d, groups int, mode PivotMode) (*Pivot, error) {
	if d != 16 || (mode != Pivot6 && mode != Half6) {
		return nil, ErrShape
	}
	p, err := PackPivot(cols, m, k, d, groups, mode)
	if err != nil || (len(p.mask.positions) != 28 && len(p.mask.positions) != 32) {
		return nil, ErrShape
	}
	p.fast = true
	return p, nil
}

func (p *Pivot) Bytes() int { return p.mask.Bytes() }

func (p *Pivot) WorkLen4() int {
	n, g := len(p.mask.positions), p.mask.groups
	full := (g + n%g) << (n / g)
	// The last group is one of the widest. It loses its last bit.
	ordinary := full - (1 << ((n - 1) / g))
	if p.mode == Pivot8 {
		return 2 * ordinary
	}
	if p.mode == Half6 {
		return 3 * (full / 4)
	}
	return 3 * (ordinary / 2)
}

func (p *Pivot) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.mask == nil || len(p.mask.words) == 0 || len(b) != 4*p.mask.k || len(dst) != 4*len(p.mask.words) || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.mode == Pivot8 {
		p.lanes(dst, b, w)
	} else {
		p.digits(dst, b, w)
	}
	return nil
}

func pivotBlockGo(w []uint32, b []int8, indices []byte, at, a, bias int) {
	for h := range 2 {
		u := uint16(bias * int(b[a+2*h]))
		v := uint16(bias * int(b[a+2*h+1]))
		w[2*at+h] = uint32(u) | uint32(v)<<16
	}
	for j, x := range indices {
		off := int(x) * 4
		for h := range 2 {
			u := uint16(int16(b[off+2*h]) - int16(b[a+2*h]))
			v := uint16(int16(b[off+2*h+1]) - int16(b[a+2*h+1]))
			for i := range 1 << j {
				y := w[2*(at+i)+h]
				w[2*(at+(1<<j)+i)+h] = uint32(uint16(y)+u) | uint32(uint16(y>>16)+v)<<16
			}
		}
	}
}

// Use the same native scan as the ordinary full-table layout. The
// final, narrowed field starts at the same offset and its high bit is 0.
func (p *Pivot) laneTables(b []int8, w []uint32, starts, widths *[5]int) int {
	u := p.mask
	n, g := len(u.positions), u.groups
	a := 4 * int(u.positions[n-1])
	native := p.degree == 16 && (n == 28 || n == 32) && quotaNative(b, w)
	at, base := 0, 0
	for j := range g {
		width, bias := (n+j)/g, 0
		if j == g-1 {
			width--
			bias = p.degree
		}
		if native {
			pivotBlock(&w[2*base], &b[0], &u.positions[at], width, &b[a], bias)
		} else {
			pivotBlockGo(w, b, u.positions[at:at+width], base, a, bias)
		}
		starts[j], widths[j] = base, width
		at += width
		base += 1 << width
	}
	if native {
		id := g - 3
		if n == 32 {
			id += 3
		}
		return id
	}
	return -1
}

func (p *Pivot) lanes(dst []int32, b []int8, w []uint32) {
	u := p.mask
	var starts, widths [5]int
	if id := p.laneTables(b, w, &starts, &widths); id >= 0 {
		unionRows(&dst[0], &u.words[0], &w[0], len(u.words), id)
		return
	}
	unionGeneric(dst, u.words, w, u.groups, &starts, &widths)
}

// Build one packed table directly from the original right rows. The
// position array already identifies the group, so no gathered B is stored.
func pivotDigits(w []uint32, base int, b []int8, indices []byte, pivot, seed int64) {
	for j, x := range indices {
		delta := phaseInput(b[4*int(x):], 0) - pivot
		if j == 0 {
			phasePair((*[3]uint32)(w[3*(base/2):]), uint64(seed), uint64(seed+delta))
		} else {
			phaseDouble(w, base, 1<<j, uint64(delta))
		}
	}
}

func (p *Pivot) digits(dst []int32, b []int8, w []uint32) {
	u := p.mask
	n, g := len(u.positions), u.groups
	a := phaseInput(b[4*int(u.positions[n-1]):], 0)
	correction := int64(p.degree)*a + phaseBias
	var starts, widths [5]int
	var negate uint32
	at, base := 0, 0
	for j := range g {
		width := (n + j) / g
		nbits, seed := width, int64(0)
		if j == g-1 {
			nbits--
			seed = correction
		} else if p.mode == Half6 {
			// With H=ceil(T/2) the low-mask entries hold M-H.
			// The complement needs -(M-H)-(T&1). Bitwise NOT
			// gives -(M-H)-1, so add one only for even T.
			nbits--
			var total int64
			for _, x := range u.positions[at : at+width] {
				total += phaseInput(b[4*int(x):], 0) - a
			}
			seed = -((total + 1) >> 1)
			correction -= seed
			negate |= uint32(^total&1) << (at + nbits)
		}
		starts[j], widths[j] = base, nbits
		pivotDigits(w, base, b, u.positions[at:at+nbits], a, seed)
		base += 1 << nbits
		at += width
	}
	if p.fast && nativeDigits(dst, u, w, p.mode, negate) {
		return
	}
	if p.mode == Half6 {
		for i, word := range u.words {
			sum := int64(bits.OnesCount32(word & negate))
			for j := 0; j < g-1; j++ {
				width := widths[j]
				x := phaseGet(w, starts[j]+int(word&((1<<width)-1)))
				sign := -int64((word >> width) & 1)
				sum += x ^ sign
				word >>= width + 1
			}
			phaseOutput(dst, i, sum+phaseGet(w, starts[g-1]+int(word)))
		}
	} else {
		for i, word := range u.words {
			var sum int64
			for j := range g {
				width := widths[j]
				sum += phaseGet(w, starts[j]+int(word&((1<<width)-1)))
				word >>= width
			}
			phaseOutput(dst, i, sum)
		}
	}
}
