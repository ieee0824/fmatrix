//go:build arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

// The caller has checked the triples and length. Pass at least one
// triple. No alignment is required for the program.
//
//go:noescape
func reclaimConflictsARM(b *sproutBlock, program *byte, count int) (bad uint32)

func (b *sproutBlock) reclaimMasks(program []byte) bool {
	return len(program) == 0 || reclaimConflictsARM(b, &program[0], len(program)/3) == 0
}
