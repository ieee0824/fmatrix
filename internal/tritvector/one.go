package tritvector

// Mul1 overwrites dst with the product of the same packed ternary panel
// used by Mul4 and one 128-element column. No conversion or work buffer
// is needed. The caller owns both the input and output slices.
func (p *Plan) Mul1(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/32 || len(b) != 128 {
		return ErrShape
	}
	mul1(dst, p.data, b, len(dst))
	return nil
}

func mul1Go(dst []int32, data []byte, b []int8, m int) {
	for i := 0; i < m; i += 2 {
		n := min(2, m-i)
		for r := range n {
			var sum int32
			for h := range 2 {
				for t := range 2 {
					x := data[i*32+n*(h*16+t*8)+8*r:][:8]
					start := 64*h + 8*t
					col := b[start : start+56]
					for s, c := range x {
						sum += int32(int8(c)>>6) * int32(col[s])
						sum += int32(int8(c<<2)>>6) * int32(col[s+16])
						sum += int32(int8(c<<4)>>6) * int32(col[s+32])
						sum += int32(int8(c<<6)>>6) * int32(col[s+48])
					}
				}
			}
			dst[i+r] = sum
		}
	}
}
