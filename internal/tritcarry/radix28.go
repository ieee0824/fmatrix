package tritcarry

// Lookup28 and Shift28 share their entire left representation. Both return
// the five original rows after five projections. Only T differs in code.
const (
	Lookup28 WideCode = 28
	Shift28  WideCode = 29
)

// URSHR(P,2) is an unsigned rounded shift. The index 32 is never needed,
// and the hardware table lookup returns zero for the possible index 64.
var table28 = [64]int8{
	0, 0, 0, 0, 16, 16, 16, 16, 16, 16, 16, 32, 32, 32, 32, 32,
	32, 32, 48, 48, 48, 48, 48, 48, 48, 64, 64, 64, 64, 64, 64, 64,
	0, -64, -64, -64, -64, -64, -64, -64, -48, -48, -48, -48, -48, -48, -48, -32,
	-32, -32, -32, -32, -32, -32, -16, -16, -16, -16, -16, -16, -16, 0, 0, 0,
}

func projectLookup28(p int8) [5]int8 {
	i := (uint16(uint8(p)) + 2) >> 2
	var t int8
	if i < 64 {
		t = table28[i]
	}
	return finish28(p, t)
}

func projectShift28(p int8) [5]int8 {
	h := int8((int16(p) + 2) >> 2)
	h += h >> 3
	t := ((h + 4) >> 3) << 4
	return finish28(p, t)
}

func finish28(p, t int8) [5]int8 {
	c := t - 28*p
	return [5]int8{p, -3 * p, t, c, -3 * c}
}

func recover28(p, a, t, c, b int32) [5]int32 {
	// Intermediate sums are modular. Each numerator before >>8 is
	// exactly 256 times a true answer and is bounded by MaxInner*32768.
	z := 4*p - 7*t
	e := (a + 3*p) >> 8
	return [5]int32{(z + 3*b) >> 8, (b + 3*c) >> 8, (c + 7*z) >> 8, (t >> 4) - 3*e, e}
}

// WithRadix28 returns another view of the same immutable packed bytes.
// Only the reconstruction changes. The overlap and any two-bit remainder
// are shared. Other alphabets require packing the original left again.
func (p *WidePlan) WithRadix28(code WideCode) (WidePlan, error) {
	if p == nil || p.core == nil || (p.code != Lookup28 && p.code != Shift28) ||
		(code != Lookup28 && code != Shift28) {
		return WidePlan{}, ErrShape
	}
	q := *p
	q.code = code
	return q, nil
}
