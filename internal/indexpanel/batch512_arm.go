//go:build arm.6 && armprobe && !purego && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

// cursor holds row-end addresses only within this NOSPLIT helper.
// The caller has verified 1..256 old-ID pairs and the 128-leaf bound.
//
//go:noescape
func batch512ExtrasARM(b *sproutBlock, pairs *byte, count int, high *byte)

func (b *batch512Block) extras(extra []byte) {
	batch512ExtrasARM(&b.sproutBlock, &extra[0], len(extra)/2, &b.high[0])
}
