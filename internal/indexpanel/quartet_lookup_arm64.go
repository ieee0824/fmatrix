//go:build !armprobe && !purego

package indexpanel

//go:noescape
func quartetLookupPack(low *uint64, tags *uint16, cols *byte, rows int, entry *uint32, perm *uint64, delta, order *uint16) (ok bool)

func (q *QuartetLookup) vector(dst *CircleFour, cols []byte) bool {
	return quartetLookupPack(&dst.low[0], &dst.tag[0], &cols[0], len(dst.low), &q.entry[0], &q.perm[0], &q.delta[0][0], &q.sort[0][0])
}
