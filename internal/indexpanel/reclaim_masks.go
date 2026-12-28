//go:build !armprobe || (armprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

// The caller has already checked each triple (x,y,z), all 1-based,
// x<y, and that no destination will be referenced by a later triple.
// Each bit is one independent row. An occupied destination invalidates
// the row even on a miss. On a hit it may alias a child, so inspect it
// only after removing the consumed bits from both child masks.
//
// Return the union of all conflicts for the native checker. On any
// conflict the entire block is disposable. No invalid slot is used
// as an array index, even after a conflict.
func (b *sproutBlock) reclaimConflictsGo(program []byte) uint32 {
	var bad uint32
	for i := 0; i < len(program); i += 3 {
		x, y, z := program[i]-1, program[i+1]-1, program[i+2]-1
		a := b.mask[x] & b.mask[y]
		if a == 0 {
			bad |= b.mask[z]
			continue
		}
		b.mask[x] ^= a
		b.mask[y] ^= a
		bad |= b.mask[z]
		b.mask[z] = a
	}
	return bad
}
