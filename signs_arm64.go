//go:build !purego

package fmatrix

//go:noescape
func signs64(c *float32, a, b *uint32, m, n, k int)

//go:noescape
func signs128(c *float32, a, b *uint32, m, n, k, blocks int)

func (p *Signs) signTiles(c []float32, rows []uint32) int {
	// No zero flags. Identical zero padding bits cancel in XOR.
	// Accumulation in each byte is at most 31 * 8 = 248.
	if p.mixed == 0 && p.words%4 == 0 && p.words <= 31*4 && p.n >= 4 {
		signs128(&c[0], &rows[0], &rows[p.words*p.m], p.m, p.n, p.k, p.words/4)
		return p.n &^ 3
	}
	if p.words != 2 || p.masks != 0 || p.n < 8 {
		return 0
	}
	signs64(&c[0], &rows[0], &rows[2*p.m], p.m, p.n, p.k)
	return p.n &^ 7
}
