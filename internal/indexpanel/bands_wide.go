//go:build !armprobe

package indexpanel

// WideBands batches the same table writes in groups of 16 pair sums.
type WideBands struct{ *Bands }

func (p *WideBands) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.Bands == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	if !quotaNative(b, work) {
		return p.Bands.Mul4(dst, b, work)
	}
	var ext circleRight
	copy(ext.b[:], b)
	copy(ext.b[512:], b[:57*4])
	bandFillWide(&work[0], &ext.b[0], &p.ds[0], len(p.ds))
	adjacentRows(&dst[0], &p.words[0], &work[0], len(p.words)/3, 1)
	return nil
}
