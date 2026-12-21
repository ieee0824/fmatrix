//go:build !purego

package fmatrix

//go:noescape
func signs64(c *float32, a, b *uint32, m, n, k int)

func (p *Signs) signTiles(c []float32, rows []uint32) int {
	if p.words != 2 || p.masks != 0 || p.n < 8 {
		return 0
	}
	signs64(&c[0], &rows[0], &rows[2*p.m], p.m, p.n, p.k)
	return p.n &^ 7
}
