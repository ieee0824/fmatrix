//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func tileBookCommand(x, y, z int, sub bool) uint32 {
	word := uint32(x | y<<9 | z<<23)
	if sub {
		word |= 1 << 19
	}
	return word
}

func TestTritBookTileExample(t *testing.T) {
	// Row 0 uses +5, +128, -127. Row 1 is its negative. Row 2 cannot
	// combine 0 and 1. Row 3 is empty. Two destinations alias a source.
	a := make([]int8, 4*128)
	a[0], a[1], a[2], a[4], a[5], a[127] = 1, 1, -1, 1, -1, -1
	for j, v := range a[:128] {
		a[128+j] = -v
	}
	a[256], a[257], a[259], a[383] = 1, -1, 1, -1
	cmd := []uint32{
		tileBookCommand(0, 1, 128, false),
		tileBookCommand(128, 2, 128, true),
		tileBookCommand(4, 5, 5, true),
	}
	for _, test := range []struct {
		dual bool
		ids  []int
		tags []byte
	}{
		{false, []int{5, 128, 127, 127, 5, 128, 0, 3, 1, 127}, []byte{128, 128, 126, 126, 126, 127, 127, 126}},
		{true, []int{10, 255, 256, 11, 254, 257, 0, 3, 6, 255}, []byte{128, 124, 125, 125}},
	} {
		var want []byte
		for _, id := range test.ids {
			want = binary.LittleEndian.AppendUint16(want, uint16(id*8))
		}
		want = append(want, test.tags...)
		got := make([]byte, len(want))
		if !tritBookTile(got, a, 4, 129, test.dual, cmd) || !bytes.Equal(got, want) {
			t.Fatalf("dual %t, got %x want %x", test.dual, got, want)
		}
	}
}

func TestTritBookTileTranspose(t *testing.T) {
	for skew := range 4 {
		a := make([]int8, 16*128+4)[skew:]
		for j := range 128 {
			for i := range 16 {
				a[128*i+j] = int8(((j*23+i*13)^(j/4+i/3))%3 - 1)
			}
		}
		for n := 1; n <= 16; n++ {
			var got [512]uint32
			for j := range got {
				got[j] = ^uint32(0)
			}
			tritBookTranspose(&got, a[:128*n], n)
			for j, v := range got[:128] {
				var want uint32
				for i := range n {
					x := a[128*i+j]
					if x == 1 {
						want |= 1 << i
					}
					if x == -1 {
						want |= 1 << (i + 16)
					}
				}
				if v != want {
					t.Fatalf("skew %d n %d col %d got %08x want %08x", skew, n, j, v, want)
				}
			}
			if got[128] != ^uint32(0) {
				t.Fatal("wrote beyond first 128 masks")
			}
		}
	}
}

// Count a scalar stream using an independent application of each instruction.
// All destinations in this test either refer to empty slots or are fully
// consumed. The scalar encoder is then given exactly that many bytes.
func tileBookTerms(a []int8, commands []uint32) int {
	terms := 0
	for len(a) > 0 {
		var items [512]int8
		for j, v := range a[:128] {
			if v != 0 {
				items[j] = v
				terms++
			}
		}
		a = a[128:]
		for _, op := range commands {
			x, y, z := op&511, op>>9&511, op>>23
			s := int8(1 - 2*int(op>>19&1))
			if items[x] != 0 && items[x] == s*items[y] {
				v := items[x]
				items[x], items[y] = 0, 0
				items[z] = v
				terms--
			}
		}
	}
	return terms
}

func TestTritBookTileAgainstBasis(t *testing.T) {
	for _, m := range []int{1, 2, 15, 16, 17, 31, 32, 33, 255, 256, 257, 4095, 4096} {
		for _, dual := range []bool{false, true} {
			slots, headers := 512, 2*m
			if dual {
				slots, headers = 256, m
			}
			for _, pairs := range []bool{false, true} {
				var prog []uint32
				if pairs {
					for j := range 64 {
						prog = append(prog, tileBookCommand(2*j, 2*j+1, slots-1-j, j%3 != 0))
					}
					for j := range 32 {
						prog = append(prog, tileBookCommand(slots-1-2*j, slots-2-2*j, 128+j, j%2 == 1))
					}
				}
				a := make([]int8, 128*m)
				for i := range m {
					for j := range 128 {
						switch i % 11 {
						case 0:
							a[128*i+j] = 1
						case 1:
							a[128*i+j] = -1
						case 2:
							// Empty after two full rows.
						default:
							a[128*i+j] = int8(((i*19+j*5)^(i*j+101))%3 - 1)
						}
					}
				}
				saved, ops := slices.Clone(a), slices.Clone(prog)
				size := headers + 2*tileBookTerms(a, prog)
				want := make([]byte, size)
				if !tritBookBasis(want, a, m, slots, dual, prog) {
					t.Fatal("scalar rejected valid input", m, slots, pairs)
				}
				for skew := range 2 {
					raw := bytes.Repeat([]byte{0x75}, size+4)
					data := raw[1+skew : size+1+skew]
					if !tritBookTile(data, a, m, slots, dual, prog) || !bytes.Equal(data, want) {
						t.Fatal("mismatch", m, slots, pairs, skew)
					}
					if raw[skew] != 0x75 || raw[1+skew+size] != 0x75 {
						t.Fatal("output guard")
					}
				}
				if !slices.Equal(saved, a) || !slices.Equal(ops, prog) {
					t.Fatal("input changed")
				}
			}
		}
	}
}

func TestTritBookTileReject(t *testing.T) {
	for _, dual := range []bool{false, true} {
		const m = 33
		n := m * 2
		if dual {
			n = m
		}
		a := make([]int8, m*128)
		dst := make([]byte, n)
		cmd := []uint32{tileBookCommand(0, 1, 0, false)}
		if !tritBookTile(dst, a, m, 128, dual, cmd) {
			t.Fatal("legal zero-hit update rejected")
		}
		for _, slots := range []int{127, 513} {
			if tritBookTile(dst, a, m, slots, dual, nil) {
				t.Fatal("bad slots", slots)
			}
		}
		if tritBookTile(nil, nil, 0, 128, dual, nil) ||
			tritBookTile(dst, a, 4097, 128, dual, nil) ||
			tritBookTile(dst, a[:len(a)-1], m, 128, dual, nil) ||
			dual && tritBookTile(dst, a, m, 257, dual, nil) {
			t.Fatal("bad shape")
		}
		for i := range m {
			a[128*i], a[128*i+1] = -1, -1
		}
		size := n + 2*m
		// The first tile cannot use space reserved for later headers.
		// An undersized offset stream may be empty even on an aligned dst.
		for _, room := range []int{0, 2, 30, 32} {
			for skew := range 2 {
				raw := make([]byte, n+room+skew)
				if tritBookTile(raw[skew:], a, m, 128, dual, cmd) {
					t.Fatal("insufficient low stream", room, skew)
				}
			}
		}
		for _, delta := range []int{-2, -1, 0, 1, 2} {
			raw := bytes.Repeat([]byte{0x73}, size+delta+2)
			ok := tritBookTile(raw[1:len(raw)-1], a, m, 128, dual, cmd)
			if ok != (delta == 0) || raw[0] != 0x73 || raw[len(raw)-1] != 0x73 {
				t.Fatal("exact destination length or guards", delta)
			}
		}
		a[len(a)-128+1] = 1
		// Both inputs are still needed on the last row of the last tile.
		for _, z := range []int{0, 1} {
			cmd[0] = tileBookCommand(0, 1, z, false)
			if tritBookTile(make([]byte, size+2), a, m, 128, dual, cmd) {
				t.Fatal("live source overwritten", z)
			}
		}
		// A disjoint old use in a row without a match is still lost.
		clear(a)
		a[0], a[1], a[len(a)-128+2] = 1, 1, -1
		cmd[0] = tileBookCommand(0, 1, 2, false)
		if tritBookTile(make([]byte, n+2), a, m, 128, dual, cmd) {
			t.Fatal("unmatched live target overwritten")
		}
	}
}

func TestTritBookTileNoScratchHeap(t *testing.T) {
	const m = 17
	a := make([]int8, 128*m)
	for i := range m {
		a[128*i], a[128*i+1] = 1, -1
	}
	cmd := []uint32{tileBookCommand(0, 1, 128, true)}
	for _, dual := range []bool{false, true} {
		size := 4 * m
		if dual {
			size = 3 * m
		}
		dst := make([]byte, size)
		if n := testing.AllocsPerRun(5, func() {
			if !tritBookTile(dst, a, m, 129, dual, cmd) {
				t.Fatal("failed to reuse an exact destination")
			}
		}); n != 0 {
			t.Fatal("unexpected heap allocations", n)
		}
	}
}

func TestTritBookTileActiveDestination(t *testing.T) {
	// The first command uses a new slot. The second command must not
	// discard it, even when its own two inputs are absent in that row.
	for _, m := range []int{1, 16, 17, 32, 33} {
		for _, dual := range []bool{false, true} {
			a := make([]int8, m*128)
			a[len(a)-2], a[len(a)-1] = -1, 1
			ops := []uint32{tileBookCommand(126, 127, 128, true), tileBookCommand(0, 1, 128, false)}
			n := 2 * m
			if dual {
				n = m
			}
			for _, size := range []int{n, n + 2} {
				if tritBookTile(make([]byte, size), a, m, 129, dual, ops) {
					t.Fatal("lost a live merged term", m, dual, size)
				}
			}
		}
	}
}
