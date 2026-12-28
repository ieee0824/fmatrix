package tritvector

// Mul2 overwrites a row-major int32[m][2] with the product of this
// panel and an int8[128][2]. Both columns share a single pass over A.
func (p *Plan) Mul2(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/16 || len(b) != 256 {
		return ErrShape
	}
	mul2(dst, p.data, b, len(dst)/2)
	return nil
}

func mul2Go(dst []int32, data []byte, b []int8, m int) {
	update2Go(dst, data, b, m, false)
}

func update2Go(dst []int32, data []byte, b []int8, m int, add bool) {
	for i := 0; i < m; i += 2 {
		n := min(2, m-i)
		for r := range n {
			var low, high int32
			if add {
				low, high = dst[2*(i+r)], dst[2*(i+r)+1]
			}
			for h := range 2 {
				for t := range 2 {
					x := data[i*32+n*(h*16+t*8)+8*r:][:8]
					for s, c := range x {
						at := 2 * (64*h + 8*t + s)
						for q := range 4 {
							v := int32(int8(c) >> 6)
							c <<= 2
							low += v * int32(b[at+32*q])
							high += v * int32(b[at+32*q+1])
						}
					}
				}
			}
			dst[2*(i+r)], dst[2*(i+r)+1] = low, high
		}
	}
}
