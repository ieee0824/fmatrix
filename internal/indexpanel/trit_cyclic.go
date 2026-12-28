//go:build !armprobe || (walkprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritWalk keeps exactly 32 bytes per row. A displacement identifies a
// whole four-trit pattern, including zero. Within each pass the table groups
// are consecutive, but lookup order is 0,2,4,...,5,3,1. The cursor stays
// live across rows, so the first lookup of the next row also moves by at
// most two groups. Only the magnitude is stored. The sign is fixed by the
// instruction position.
type TritWalk struct {
	data   []byte
	groups int
}

func (p *TritWalk) Bytes() int        { return len(p.data) }
func (p *TritWalk) BackingBytes() int { return cap(p.data) }
func (p *TritWalk) WorkLen4() int     { return 2 * 81 * p.groups }

// The two-digit path starts at zero. Neighboring patterns change a
// single coefficient by a single step. Reverse the low path for odd high
// IDs so the connection between successive strips costs one step too.
func tritWalkID(x *[4]int8) (int, bool) {
	if uint8(x[0]+1) > 2 || uint8(x[1]+1) > 2 || uint8(x[2]+1) > 2 || uint8(x[3]+1) > 2 {
		return 0, false
	}
	rank := [9]byte{4, 5, 6, 3, 0, 7, 2, 1, 8}
	l := int(rank[4+3*x[0]+x[1]])
	h := int(rank[4+3*x[2]+x[3]])
	if h&1 != 0 {
		l = 8 - l
	}
	return 9*h + l, true
}

// PackTritWalk takes a peak of 3 (1944 B), 6 (3888 B), or 32 (20736 B)
// groups. The final short pass has two groups. No isolated group occurs.
func PackTritWalk(a []int8, m, k, groups int) (*TritWalk, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m || groups != 3 && groups != 6 && groups != 32 {
		return nil, ErrShape
	}
	p := &TritWalk{data: make([]byte, m*32), groups: groups}
	for start := 0; start < 32; start += groups {
		g := min(groups, 32-start)
		cursor := 81
		for i := range m {
			for j := range g {
				ordinal := j * 2
				if ordinal >= g {
					ordinal = 2*g - 1 - ordinal
				}
				at := i*128 + 4*(start+ordinal)
				id, ok := tritWalkID((*[4]int8)(a[at:]))
				if !ok {
					return nil, ErrShape
				}
				next := 81*ordinal + id
				step := next - cursor
				if j == 0 || j > g/2 {
					step = -step
				}
				if step <= 0 || step > 242 {
					return nil, ErrShape
				}
				p.data[32*i+start+j] = byte(step)
				cursor = next
			}
		}
	}
	return p, nil
}

func (p *TritWalk) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/8 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeWalk(dst, b, w) {
		p.walkGo(dst, b, w)
	}
	return nil
}

func walkNine(x, y uint64) [9]uint64 {
	nx, ny := tritMinus(x), tritMinus(y)
	return [9]uint64{0, x, roundAdd(x, ny, false), ny, roundAdd(nx, ny, false), nx, roundAdd(nx, y, false), y, roundAdd(x, y, false)}
}

func walkTableGo(w []uint32, b []int8, g int) {
	for t := range g {
		a := walkNine(codeInput(b, 4*t, false), codeInput(b, 4*t+1, false))
		h := walkNine(codeInput(b, 4*t+2, false), codeInput(b, 4*t+3, false))
		for j, u := range h {
			at := 81*t + 9*j
			if j&1 == 0 {
				for k, v := range a {
					putRoundEntry(w, at+k, roundAdd(u, v, false))
				}
			} else {
				for k, v := range a {
					putRoundEntry(w, at+8-k, roundAdd(u, v, false))
				}
			}
		}
	}
}

func (p *TritWalk) walkGo(dst []int32, b []int8, w []uint32) {
	m := len(p.data) / 32
	saved := dst[2*m:]
	for start := 0; start < 32; start += p.groups {
		g := min(p.groups, 32-start)
		walkTableGo(w, b[16*start:], g)
		cursor := 81
		for i := range m {
			row := p.data[i*32+start : i*32+start+g]
			var z uint64
			if start != 0 {
				z = uint64(uint32(saved[2*i])) | uint64(uint32(saved[2*i+1]))<<32
			}
			cursor -= int(row[0])
			z = roundAdd(z, roundEntry(w, cursor), false)
			for _, x := range row[1 : 1+g/2] {
				cursor += int(x)
				z = roundAdd(z, roundEntry(w, cursor), false)
			}
			for _, x := range row[1+g/2:] {
				cursor -= int(x)
				z = roundAdd(z, roundEntry(w, cursor), false)
			}
			if start+g == 32 {
				projectStore(dst[4*i:], z)
			} else {
				saved[2*i], saved[2*i+1] = int32(z), int32(z>>32)
			}
		}
	}
}
