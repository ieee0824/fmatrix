package tritvector

// Mul4Wide multiplies the existing packed left by a row-major 128-by-4
// right. Full twelve-row groups can share one read of the right on I8MM.
// Any remainder uses the normal Mul4 reader. No workspace is required.
func (p *Plan) Mul4Wide(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(p.data)%32 != 0 || len(dst) != len(p.data)/8 || len(b) != 512 {
		return ErrShape
	}
	m := len(p.data) / 32
	done := wideStart(dst, p.data, b, m)
	if done < m {
		mul(dst[4*done:], p.data[32*done:], b, m-done)
	}
	return nil
}
