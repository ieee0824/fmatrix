package lowbit

// Quad groups four adjacent positions of four packed row pairs.
// Element 4*r+j in a vector is the j-th value of row pair r.
// This permits a dot instruction with a broadcast group of four x
// values, keeping each answer in its own lane. The representation
// is available for fixed four-bit pairs with either zero point.
func (s *ScaledLeft) Quad() (*ScaledLeft, error) {
	if s.layout.width != 4 {
		return nil, ErrWidth
	}
	if s.index != nil || s.entropy != nil {
		return nil, ErrShape
	}
	if s.quad {
		return s, nil
	}
	out := *s
	out.quad = true
	out.layout.data = make([]int8, len(s.layout.data))
	for i := 0; i < len(s.layout.data); i += 64 {
		transposeWords(out.layout.data[i:i+64], s.layout.data[i:i+64])
	}
	return &out, nil
}

func transposeWords(dst, src []int8) {
	for row := range 4 {
		for col := range 4 {
			a := row*16 + col*4
			b := col*16 + row*4
			copy(dst[b:b+4], src[a:a+4])
		}
	}
}

// Recover signed pairs with offsets 0 or 8. x contains only this
// group, whose first position start may be unaligned.
func quadDot(data, x []int8, start int, centered bool, correction int32) (out [8]int32) {
	round := int32(0)
	if centered {
		round = 8
	}
	for j, v := range x {
		t := start + j
		p := data[t/4*16:][:16]
		for r := range 4 {
			z := int32(p[r*4+t%4])
			out[r] += ((z + round) >> 4) * int32(v)
			out[r+4] += z * int32(v)
		}
	}
	for i := range 4 {
		out[i+4] -= (out[i] << 4) + correction
	}
	return
}
