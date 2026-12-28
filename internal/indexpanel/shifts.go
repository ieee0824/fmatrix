//go:build !armprobe || (shiftsprobe && overlapprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

// ShiftMode controls only how the shortest signed terms are chosen.
// Each returned program uses the same product code as WindowAligned,
// except that ShiftCached uses the header dictionary of WindowBook.
type ShiftMode byte

const (
	ShiftSingle ShiftMode = iota
	ShiftBatch
	ShiftLocal
	ShiftCached
	ShiftBypass // no change to the initial shortest path
	ShiftPath   // same DP as WindowTuned through the common conversion path
)

// The two changed covering coefficients are equal before the move.
// An optimum cannot have two paid incidences at either site. To stay
// optimal, both sites must already pay one incidence on the outside.
// Bit i marks the pair i,i+1. Carry the two neighbours across word edges.
func (v *turnParts) adjustable(j int) uint32 {
	s, e := v.singles[j], v.ends[j]
	a, b := s|e<<1, (s|e)>>1
	if j != 0 {
		a |= v.ends[j-1] >> 31
	}
	if j != 3 {
		b |= (v.singles[j+1] | v.ends[j+1]) << 31
	}
	return a & b
}

func (v *turnParts) change(j int, starts uint32) {
	v.singles[j] ^= starts | starts<<1
	v.ends[j] ^= starts>>1 | starts<<1
	if j != 0 {
		v.ends[j-1] ^= starts << 31
	}
	if j != 3 {
		v.singles[j+1] ^= starts >> 31
		v.ends[j+1] ^= starts >> 31
	}
}

// Try exactly |delta| moves in one direction. Batch reads all decisions
// from the same old masks. Local refreshes after each individual move.
// A failed attempt is rolled back by the caller.
func (v *turnParts) move(delta int, batch bool) bool {
	need := max(delta, -delta)
	var flip uint32
	if delta > 0 {
		flip = ^uint32(0)
	}
	for need > 0 {
		var changes [4]uint32
		left := need
		for j := range 4 {
			u := v.raw[j] ^ v.singles[j] ^ flip
			for m := v.adjustable(j) & u; m != 0; m &= m - 1 {
				changes[j] |= m & -m
				left--
				if !batch || left == 0 {
					break
				}
			}
			if !batch && left < need || left == 0 {
				break
			}
		}
		if left == need || batch && left > 0 {
			return false
		}
		for j, b := range changes {
			if b != 0 {
				v.change(j, b)
			}
		}
		need = left
	}
	v.plus -= delta
	v.minus += delta
	return true
}

func (v *turnParts) adjust(mode ShiftMode) {
	f, n := v.plus+v.minus, v.minus
	r, t := f&3, n&3
	if t <= r {
		return
	}
	// The nearest acceptable residue on each side suffices. Prefer
	// the smaller number of subtractions on equal distances.
	a, b := r-t, 4-t
	if -a > b {
		a, b = b, a
	}
	before := *v
	for _, delta := range [2]int{a, b} {
		if mode == ShiftSingle && (delta < -1 || delta > 1) {
			break
		}
		if n+delta < 0 || n+delta >= f {
			continue
		}
		if v.move(delta, mode == ShiftBatch) {
			return
		}
		*v = before
	}
}

func PackShifts(a []int8, m, k int, mode ShiftMode) (*SignedWindow, error) {
	if k < 1 || k > 128 || m < 1 || m > len(a)/k || len(a) != m*k || mode > ShiftPath ||
		m > (int(^uint(0)>>1)-514)/(k+3) {
		return nil, ErrShape
	}
	var rows []byte
	if k%8 == 0 {
		var err error
		rows, err = packOctets(a, m, k, false, true)
		if err != nil {
			return nil, err
		}
	} else {
		p, e := PackBinaryLUT(a, m, k, 8)
		if e != nil {
			return nil, e
		}
		rows = p.rows
	}
	step := (k + 7) / 8
	n := 2 * m
	for r := rows; len(r) > 0; r = r[step:] {
		v := turnMark(r[:step])
		n += v.plus + v.minus
	}
	out := windowWriter{make([]byte, n), 0, n}
	writer := WindowAligned
	if mode == ShiftPath {
		writer = WindowTuned
	}
	for r := rows; len(r) > 0; r = r[step:] {
		v := turnMark(r[:step])
		if mode <= ShiftCached {
			v.adjust(mode)
		}
		out.write(&v, k, writer, 0)
	}
	if out.lo != out.hi || out.lo&3 != 0 {
		return nil, ErrShape
	}
	kind := WindowAligned
	if mode == ShiftCached {
		out.dst = windowBook(out.dst, m)
		kind = WindowBook
	}
	return &SignedWindow{m, k, kind, out.dst}, nil
}
