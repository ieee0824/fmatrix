package tritdense

// MulPinned handles exactly k=128 and n=1 on the same packed left as Mul.
// On ARM64 with SDOT all 128 fresh right bytes stay in registers while
// the kernel traverses the matrix. No additional workspace is required.
func (p *Plan) MulPinned(dst []int32, b []int8) error {
	if p == nil || p.k != 128 || p.m < 1 || len(dst) != p.m || len(b) != 128 {
		return ErrShape
	}
	if !pinned(dst, p.data, b, p.m) {
		s := p.m / 8
		multiplyGo(dst, p.data, b, s, 16, 1, 1)
		if p.m%8 != 0 {
			var out [8]int32
			multiplyGo(out[:], p.data[s*1024:], b, 1, 16, 1, 1)
			copy(dst[s*8:], out[:])
		}
	}
	return nil
}
