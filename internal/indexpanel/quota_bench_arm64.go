//go:build chainbench && !purego && !armprobe

package indexpanel

// CopyQuotaRows keeps all addresses fixed between benchmark batches.
// Both plans must have exactly the same shape and table format.
func (p *Quota) CopyQuotaRows(other *Quota) {
	if p.pairs != other.pairs || len(p.words) != len(other.words) {
		panic("different quota layouts")
	}
	copy(p.words, other.words)
}
