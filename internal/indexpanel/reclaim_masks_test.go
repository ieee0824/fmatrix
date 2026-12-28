//go:build !armprobe || (armprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "testing"

// Each lane starts in one of all 32 possible states of five slots.
// Enumerate every structurally legal program over those slots. The
// scalar model stores a set of live IDs per lane, not a set of lanes
// per ID, and stops at that lane's first occupied destination.
func TestReclaimMasksAll(t *testing.T) {
	ids := [...]byte{1, 2, 127, 254, 255}
	var initial [5]uint32
	var bit [256]uint
	for j, x := range ids {
		bit[x] = 1 << j
		for lane := range 32 {
			if lane&(1<<j) != 0 {
				initial[j] |= 1 << lane
			}
		}
	}
	var raw [3*4 + 3]byte
	var b sproutBlock
	b.mask[255], b.cursor[0], b.row[31][127] = 0x71232411, 0x9fd46249, 0xa9
	count := 0
	var visit func([]byte, uint)
	visit = func(prog []byte, used uint) {
		var want [5]uint32
		var bad uint32
		for lane := range 32 {
			state := uint(lane)
			ok := true
			for k := 0; k < len(prog); k += 3 {
				children := bit[prog[k]] | bit[prog[k+1]]
				z := bit[prog[k+2]]
				hit := state&children == children
				if hit {
					state &^= children
				}
				if state&z != 0 {
					bad |= 1 << lane
					ok = false
					break
				}
				if hit {
					state |= z
				}
			}
			if ok {
				for j := range want {
					if state&(1<<j) != 0 {
						want[j] |= 1 << lane
					}
				}
			}
		}
		count++
		for j, x := range ids {
			b.mask[x-1] = initial[j]
		}
		if got := b.reclaimConflictsGo(prog); got != bad {
			t.Fatal("conflicts", prog, got, bad)
		}
		for j, x := range ids {
			if b.mask[x-1]&^bad != want[j] {
				t.Fatal("valid lanes", prog, x, b.mask[x-1], want[j])
			}
			b.mask[x-1] = initial[j]
		}
		if got := b.reclaimMasks(prog); got != (bad == 0) {
			t.Fatal("admission", prog, got, bad)
		}
		// Silencing precisely the invalid lanes must now succeed.
		for j, x := range ids {
			b.mask[x-1] = initial[j] &^ bad
		}
		if !b.reclaimMasks(prog) {
			t.Fatal("clean lanes", prog)
		}
		for j, x := range ids {
			if b.mask[x-1] != want[j] {
				t.Fatal("output", prog, x, b.mask[x-1], want[j])
			}
		}
		for i, x := range ids {
			for _, y := range ids[i+1:] {
				for _, z := range ids {
					if used&(bit[x]|bit[y]|bit[z]) == 0 {
						visit(append(prog, x, y, z), used|bit[z])
					}
				}
			}
		}
	}
	visit(raw[1:1], 0)
	if count != 33651 || b.mask[255] != 0x71232411 || b.cursor[0] != 0x9fd46249 || b.row[31][127] != 0xa9 {
		t.Fatal("coverage or guard", count)
	}
	t.Log(count, "programs x 32 initial states")
}

func TestReclaimMasksTransfer(t *testing.T) {
	// Same original row widths and column frequencies. In the second
	// matrix the old user of slot 1 survives because no row hits (1,2).
	var b sproutBlock
	p := []byte{1, 2, 1}
	b.mask[0], b.mask[1], b.mask[2] = 1, 1, 2
	if !b.reclaimMasks(p) || b.mask[0] != 1 || b.mask[1] != 0 || b.mask[2] != 2 {
		t.Fatal("training")
	}
	b.mask[0], b.mask[1], b.mask[2] = 1, 2, 1
	if b.reclaimMasks(p) {
		t.Fatal("transfer")
	}
	// A non-alias destination with exactly the same live rows as
	// the new sum is still occupied. Equality cannot justify a write.
	b.mask[0], b.mask[1], b.mask[254] = 0x80000001, 0x80000001, 0x80000001
	if b.reclaimMasks([]byte{1, 2, 255}) {
		t.Fatal("distinct live destination")
	}
	// A late conflict is not fixed by a subsequent successful step.
	b.mask[0], b.mask[1], b.mask[2], b.mask[3], b.mask[4] = 3, 3, 0, 0x80000000, 0
	if got := b.reclaimConflictsGo([]byte{1, 2, 3, 1, 2, 4, 1, 2, 5}); got != 0x80000000 {
		t.Fatal("last lane dropped", got)
	}
}

func TestReclaimMasksLongest(t *testing.T) {
	// Two distinct children must still be available at the last
	// instruction, hence 254 is the largest structurally valid length.
	var raw [3*254 + 3]byte
	for off := 0; off < 4; off++ {
		var b sproutBlock
		program := raw[off : off+3*254]
		b.mask[254], b.mask[255] = 0xffffffff, 0x56123478
		for i := range 254 {
			program[3*i], program[3*i+1], program[3*i+2] = byte(i+1), 255, byte(i+1)
			b.mask[i] = uint32(1) << i
		}
		if !b.reclaimMasks(program) || b.mask[254] != 0 || b.mask[255] != 0x56123478 {
			t.Fatal("max length", off)
		}
		for i := range 254 {
			if b.mask[i] != uint32(1)<<i {
				t.Fatal("slot", off, i)
			}
		}
	}
}
