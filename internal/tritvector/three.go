package tritvector

// Mul3 overwrites the row-major int32[m][3] output from this packed left and
// the current row-major int8[128][3] right. No external scratch is required.
func (p *Plan) Mul3(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(p.data)%32 != 0 || len(dst) != 3*(len(p.data)/32) || len(b) != 384 {
		return ErrShape
	}
	mul3(dst, p.data, b, len(p.data)/32)
	return nil
}

func mul3Go(dst []int32, data []byte, b []int8, m int) {
	for i := 0; i < m; i += 2 {
		n := min(2, m-i)
		for r := range n {
			var u, v, w int32
			for h := range 2 {
				for t := range 2 {
					x := data[i*32+n*(16*h+8*t)+8*r:][:8]
					for s, c := range x {
						base := 3 * (64*h + 8*t + s)
						for q := range 4 {
							a := int32(int8(c) >> 6)
							c <<= 2
							pos := base + 48*q
							u += a * int32(b[pos])
							v += a * int32(b[pos+1])
							w += a * int32(b[pos+2])
						}
					}
				}
			}
			at := 3 * (i + r)
			dst[at], dst[at+1], dst[at+2] = u, v, w
		}
	}
}
