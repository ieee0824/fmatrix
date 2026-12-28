//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"
)

func tritBasisWord(x, y, z int, sub bool) uint32 {
	w := uint32(x) | uint32(y)<<9 | uint32(z)<<23
	if sub {
		w |= 1 << 19
	}
	return w
}

// The exact bodies come from trit_joint_basis.wire on these six rows.
// Both source aliases, a later overwrite of neither source, unsigned
// endpoint order, negative instances, and the final byte offset 4088.
func TestTritBookBasisWire(t *testing.T) {
	rows := [6][128]int8{
		{-1, 1, -1, -1, 1, 1},
		{1, -1, 1, 1, -1, -1},
		{0, 1, 0, -1, 0, 1},
		{-1, 1, -1, -1, -1, -1, 1, 1},
		{},
		{0, -1, -1, -1},
	}
	var a []int8
	for i := range rows {
		a = append(a, rows[i][:]...)
	}
	for _, q := range []struct {
		dual  bool
		slots int
		body  string
	}{
		{false, 512, "0000f80f0000f80f08002800180030003800f80f0000080010007e8080807f7d7f7e7e80807e"},
		{true, 256, "0000f00f0800f80f100038005000080060007000f00f180028007e807c7d7e7e"},
	} {
		// Initialize the intermediate slots with a valid but unused
		// difference. Its inputs have the same sign wherever present.
		var ops []uint32
		for j := 128; j < q.slots-1; j++ {
			ops = append(ops, tritBasisWord(6, 7, j, true))
		}
		ops = append(ops, tritBasisWord(1, 0, 0, true), tritBasisWord(2, 3, 2, false),
			tritBasisWord(0, 2, q.slots-1, true), tritBasisWord(4, 5, 0, false))
		want, err := hex.DecodeString(q.body)
		if err != nil {
			t.Fatal(err)
		}
		savedA, savedOps := slices.Clone(a), slices.Clone(ops)
		for size := len(want) - 3; size <= len(want)+3; size++ {
			storage := bytes.Repeat([]byte{0xbd}, size+2)
			dst := storage[1 : 1+size : 1+size]
			ok := tritBookBasis(dst, a, len(rows), q.slots, q.dual, ops)
			if ok != (size == len(want)) || ok && !bytes.Equal(dst, want) {
				t.Fatalf("dual=%v size=%d accepted=%v got %x want %x", q.dual, size, ok, dst, want)
			}
			if storage[0] != 0xbd || storage[size+1] != 0xbd {
				t.Fatal("guard changed")
			}
		}
		out := make([]byte, len(want))
		if n := testing.AllocsPerRun(4, func() {
			if !tritBookBasis(out, a, len(rows), q.slots, q.dual, ops) {
				t.Fatal("repack")
			}
		}); n != 0 {
			t.Fatalf("unexpected allocations %g", n)
		}
		if !slices.Equal(a, savedA) || !slices.Equal(ops, savedOps) || !bytes.Equal(out, want) {
			t.Fatal("unstable conversion")
		}
	}
}

func TestTritBookBasisEndpoints(t *testing.T) {
	for _, m := range []int{1, 2, 31, 32, 33, 4096} {
		a := make([]int8, 128*m)
		for j := range min(256, len(a)) {
			a[j] = int8(1 - 2*(j/128))
		}
		for _, dual := range []bool{false, true} {
			h := 2
			if dual {
				h = 1
			}
			want := bytes.Repeat([]byte{128}, 256*min(m, 2)+h*m)
			for i := range min(2, m) {
				for j := range 128 {
					id := j
					if dual {
						id = j*2 + i
					}
					binary.LittleEndian.PutUint16(want[256*i+2*j:], uint16(id*8))
				}
				want[len(want)-1-(h*i+i%h)] = 0
			}
			got := bytes.Repeat([]byte{0x5a}, len(want))
			if !tritBookBasis(got, a, m, 128, dual, nil) || !bytes.Equal(got, want) {
				t.Fatalf("full and empty rows m=%d dual=%v", m, dual)
			}
		}
	}
}

func TestTritBookBasisLiveOverwrite(t *testing.T) {
	// The first 32 rows have no survivors. Test the last row, both
	// hits and misses, matching and opposite signs and both aliases.
	const m = 33
	for _, q := range []struct {
		row [3]int8
		ops []uint32
	}{
		{[3]int8{1, 0, 0}, []uint32{tritBasisWord(0, 1, 0, false)}},
		{[3]int8{1, 1, 0}, []uint32{tritBasisWord(0, 1, 1, true)}},
		{[3]int8{1, 1, -1}, []uint32{tritBasisWord(0, 1, 2, false)}},
		{[3]int8{0, 0, 1}, []uint32{tritBasisWord(0, 1, 2, false)}},
		{[3]int8{1, -1, 0}, []uint32{tritBasisWord(0, 1, 128, true), tritBasisWord(2, 3, 128, false)}},
	} {
		var a [m * 128]int8
		copy(a[(m-1)*128:], q.row[:])
		for _, dual := range []bool{false, true} {
			headers := 2 * m
			if dual {
				headers = m
			}
			// Include the length a lossy implementation would have produced.
			for width := 0; width <= 3; width++ {
				if tritBookBasis(make([]byte, headers+2*width), a[:], m, 129, dual, q.ops) {
					t.Fatalf("accepted live overwrite %v %v", q.row, q.ops)
				}
			}
		}
	}
}

func TestTritBookBasisShape(t *testing.T) {
	a := make([]int8, 128)
	if tritBookBasis(nil, nil, 0, 128, false, nil) ||
		tritBookBasis(make([]byte, 4097), make([]int8, 4097*128), 4097, 128, true, nil) ||
		tritBookBasis(make([]byte, 1), a[:127], 1, 128, true, nil) ||
		tritBookBasis(make([]byte, 1), a, 1, 127, true, nil) ||
		tritBookBasis(make([]byte, 1), a, 1, 257, true, nil) ||
		tritBookBasis(make([]byte, 2), a, 1, 513, false, nil) ||
		tritBookBasis(nil, a, 1, 128, false, nil) ||
		tritBookBasis(make([]byte, 260), a, 1, 128, false, nil) {
		t.Fatal("invalid shape")
	}
}
