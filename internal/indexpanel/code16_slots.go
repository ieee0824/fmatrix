//go:build !armprobe || code16probe

package indexpanel

// CodeSlots is a control for arbitrary supports of size at most five.
// The common record width is the observed maximum, not the codebook
// maximum. Position 128 is an actual zero in the widened right operand.
type CodeSlots struct {
	m    int
	data []byte
}

func (p *CodeSlots) Bytes() int { return len(p.data) }
func (p *CodeSlots) WorkLen4() int {
	if p.data[0] == 0 {
		return 0
	}
	return 2 * 129
}

func PackCodeSlots(a []int8, m, k int) (*CodeSlots, error) {
	if k != 128 || m <= 0 || m > len(a)/128 || len(a) != 128*m {
		return nil, ErrShape
	}
	d := 0
	for i := range m {
		n := 0
		for _, x := range a[i*k : (i+1)*k] {
			if uint8(x) > 1 {
				return nil, ErrShape
			}
			n += int(x)
		}
		if n > 5 {
			return nil, ErrShape
		}
		d = max(d, n)
	}
	raw := make([]byte, 1+m*d)
	raw[0] = byte(d)
	for i := range m {
		at := 1 + i*d
		end := at + d
		for j, x := range a[i*k : (i+1)*k] {
			if x == 1 {
				raw[at] = byte(j)
				at++
			}
		}
		for at < end {
			raw[at] = 128
			at++
		}
	}
	return &CodeSlots{m, raw}, nil
}

func (p *CodeSlots) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(b) != 512 || len(dst) != p.m*4 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	d := int(p.data[0])
	if d == 0 {
		clear(dst)
		return nil
	}
	if codeSlotsNative(dst, b, w, p.data[1:], d) {
		return nil
	}
	for j := range 129 {
		putRoundEntry(w, j, codeInput(b, j, false))
	}
	for i := range p.m {
		codeFive(dst[4*i:], b, p.data[1+i*d:1+(i+1)*d], w)
	}
	return nil
}
