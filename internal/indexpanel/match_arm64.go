//go:build !purego && (!armprobe || matchprobe)

package indexpanel

//go:noescape
func singleRows(dst *int32, table *int8, codes *byte, desc *panel, blocks, count, wide int)

func (p *Matched) columnBlocks(dst []int32, table []int8) int {
	n := p.body.m / 32
	if p.layout == MatchSingle {
		singleRows(&dst[0], &table[0], &p.body.index[0], &p.body.panels[0], n, buckets, 0)
	} else {
		narrowRows(&dst[0], &table[0], &p.body.index[0], &p.body.panels[0], n, buckets, 0)
	}
	return 32 * n
}
