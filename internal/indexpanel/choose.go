//go:build !armprobe

package indexpanel

// PackLocalM2 selects a plan once, for repeated products with new right
// operands on one M2 thread. The cutoffs are empirical, not bounds. They
// do not include packing time. Each sorted row must have 16 distinct
// positions on the 128-cycle, contained in 24 consecutive positions.
func PackLocalM2(cols []byte, m, k, d int) (Product, error) {
	var p Product
	var err error
	switch {
	case m <= 448:
		// The other three encoders already reject nonlocal rows.
		if k != 128 || d != 16 || !validColumns(cols, m, k, d) {
			return nil, ErrShape
		}
		for i := range m {
			if _, _, ok := foldMask((*[16]byte)(cols[16*i:])); !ok {
				return nil, ErrShape
			}
		}
		p, err = PackShapes(cols, m, k, d)
	case m <= 4608:
		p, err = PackWindow(cols, m, k, d, 6)
	case m <= 10944:
		p, err = PackFold(cols, m, k, d, 4, true)
	default:
		p, err = PackOffsets(cols, m, k, d, Rank5)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}
