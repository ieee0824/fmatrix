//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"slices"
	"strconv"
	"testing"
)

// Block 0 uses X-Y at slot 0 and X+Y at slot 1. Block 1 uses its
// original singleton at slot 2. All other columns are zero in this test.
func tritLUTTestPair(hashed bool) ([]int8, []uint32, []byte) {
	a := make([]int8, 3*128)
	a[0], a[1], a[2] = 1, -1, -1
	a[128], a[129], a[130] = -1, -1, 1
	cmds := []uint32{1<<9 | 1<<23, 0, 1<<9 | 1<<19}
	size, shift := 130, 0
	if hashed {
		size, shift = 8, 29
	}
	h := make([]byte, 260+2*size)
	h[0], h[1], h[132] = 127, byte(shift), 2
	binary.LittleEndian.PutUint16(h[2:], uint16(size))
	for j := range 128 {
		h[4+j] = byte(j)
	}
	for i := 133; i < 259; i++ {
		h[i] = 1
	}
	for j, key := range []uint32{2, 4, 1<<12 | 1} {
		index := [3]int{1, 3, 4}[j]
		if hashed {
			index = int((key * 0x9e3779b1) >> 29)
			for h[260+2*index] != 0 {
				index = (index + 1) % size
			}
		}
		h[260+2*index] = byte(j + 1)
	}
	return a, cmds, h
}

func tritLUTTestBody(t *testing.T, a []int8, slots int, dual bool, cmds []uint32, hints, want []byte) {
	t.Helper()
	before, oldCmds, oldHints := slices.Clone(a), slices.Clone(cmds), bytes.Clone(hints)
	buf := bytes.Repeat([]byte{0xd3}, len(want)+2)
	dst := buf[1 : len(buf)-1]
	if !tritBookLUT(dst, a, len(a)/128, slots, dual, cmds, hints) {
		t.Fatalf("rejected %d rows, slots=%d dual=%v commands=%d hints=%d", len(a)/128, slots, dual, len(cmds), len(hints))
	}
	if !bytes.Equal(want, dst) {
		for i, x := range dst {
			if x != want[i] {
				t.Fatalf("byte %d got %d want %d", i, x, want[i])
			}
		}
	}
	if buf[0] != 0xd3 || buf[len(buf)-1] != 0xd3 || !slices.Equal(a, before) ||
		!slices.Equal(cmds, oldCmds) || !bytes.Equal(hints, oldHints) {
		t.Fatal("input or sentinel changed")
	}
}

func TestTritBookLUTPair(t *testing.T) {
	for _, hashed := range []bool{false, true} {
		a, c, h := tritLUTTestPair(hashed)
		tritLUTTestBody(t, a, 128, false, c, h, []byte{0, 0, 16, 0, 16, 0, 8, 0, 128, 128, 127, 127, 127, 127})
		tritLUTTestBody(t, a, 128, true, c, h, []byte{0, 0, 40, 0, 24, 0, 32, 0, 128, 126, 126})
		// Interchange the two signed input rows without changing the hint.
		copy(a[:3], []int8{-1, -1, 1})
		copy(a[128:131], []int8{1, -1, -1})
		tritLUTTestBody(t, a, 128, false, c, h, []byte{16, 0, 8, 0, 0, 0, 16, 0, 128, 128, 127, 127, 127, 127})
	}
}

func TestTritBookLUTLimits(t *testing.T) {
	h := make([]byte, 260+2*128)
	h[0], h[2] = 128, 128
	for j := range 128 {
		h[4+j], h[132+j] = byte(j), 1
	}
	a := make([]int8, 128)
	tritLUTTestBody(t, a, 128, false, nil, h, []byte{128, 128})
	tritLUTTestBody(t, a, 128, true, nil, h, []byte{128})
	var want []byte
	for i := range a {
		a[i] = -1
		h[260+2*i] = byte(i + 1)
		want = binary.LittleEndian.AppendUint16(want, uint16(8*i))
	}
	tritLUTTestBody(t, a, 128, false, nil, h, append(want, 0, 128))
	for j := range a {
		a[j] = 1
	}
	tritLUTTestBody(t, a, 128, false, nil, h, append(want, 128, 0))
	// The last logical slot may be 511, and the negative member of
	// dual slot 255 is likewise physical slot 511.
	a, _, h = tritLUTTestPair(false)
	cmd := []uint32{1<<9 | 511<<23, 1<<9 | 1<<19}
	binary.LittleEndian.PutUint16(h[266:], 512)
	tritLUTTestBody(t, a, 512, false, cmd, h, []byte{0, 0, 16, 0, 16, 0, 248, 15, 128, 128, 127, 127, 127, 127})
	cmd[0] = 1<<9 | 255<<23
	binary.LittleEndian.PutUint16(h[266:], 256)
	tritLUTTestBody(t, a, 256, true, cmd, h, []byte{0, 0, 40, 0, 248, 15, 32, 0, 128, 126, 126})
}

func TestTritBookLUTWide(t *testing.T) {
	// Maximum width, both signs of the largest key, and the last block
	// first in the physical input. All seven updates overwrite x in place.
	const m = 4096
	h := make([]byte, 132+16+4)
	h[0], h[1], h[2] = 16, 31, 2
	for j := range 128 {
		h[4+j] = byte(127 - j)
	}
	for j := range 16 {
		h[132+j] = 8
	}
	key := uint32(3280)
	h[148+2*((key*0x9e3779b1)>>31)] = 128
	var cmds []uint32
	for y := uint32(126); y >= 120; y-- {
		cmds = append(cmds, 127|y<<9|127<<23)
	}
	a, want := make([]int8, 128*m), make([]byte, 4*m)
	for i := range m {
		for j := 120; j < 128; j++ {
			a[128*i+j] = 1 - 2*int8(i&1)
		}
		binary.LittleEndian.PutUint16(want[2*i:], 127*8)
		want[4*m-1-2*i], want[4*m-2-2*i] = byte(127+i%2), byte(128-i%2)
	}
	tritLUTTestBody(t, a, 128, false, cmds, h, want)
	a[128*m-1] = 0
	if tritBookLUT(want, a, m, 128, false, cmds, h) {
		t.Fatal("unknown key in last row")
	}
}

func TestTritBookLUTRejects(t *testing.T) {
	a, c, h := tritLUTTestPair(false)
	reject := func(cmds []uint32, hints []byte, size int) {
		t.Helper()
		if tritBookLUT(make([]byte, size), a, 3, 128, false, cmds, hints) {
			t.Fatal("accepted bad LUT")
		}
	}
	for _, n := range []int{0, 1, 2, 12, 13, 15, 16} {
		reject(c, h, n)
	}
	for _, n := range []int{0, 3, 131, 132, 257, 259, len(h) - 1} {
		reject(c, h[:n], 14)
	}
	for _, k := range []int{0, 1, 2, 4, 132, 133, 258, 259, 262, 263, 266, 268, 270} {
		bad := bytes.Clone(h)
		bad[k] ^= 1
		reject(c, bad, 14)
	}
	for _, u := range []struct{ i, v int }{{0, 129}, {1, 32}, {4, 128}, {132, 9}, {262, 2}, {270, 4}} {
		bad := bytes.Clone(h)
		bad[u.i] = byte(u.v)
		reject(c, bad, 14)
	}
	for _, cmd := range [][]uint32{
		nil, c[:1], c[:2], {c[0], 0, 1 << 9},
		{c[0] | 1<<18, 0, c[2]}, {c[0] | 1<<22, 0, c[2]},
		{128 << 9}, {1<<9 | 128<<23}, {2 << 9},
		{1<<9 | 3<<23, c[0], c[1], c[2]}, // unused write
	} {
		reject(cmd, h, 14)
	}
	for _, slots := range []int{0, 127, 129, 513} {
		if tritBookLUT(make([]byte, 14), a, 3, slots, false, c, h) {
			t.Fatal("wrong peak", slots)
		}
	}
	a[0] = 0 // replaces X-Y with -Y, absent in this directory
	reject(c, h, 14)
	_, _, sparse := tritLUTTestPair(true)
	reject(c, sparse, 14)
}

// The Python checker passes temporary records on stdin, with no inputs
// committed to this package. The production caller converts the same
// physical words to logical IDs before invoking tritBookLUT.
func TestTritBookLUTPlans(t *testing.T) {
	s := os.Getenv("FMATRIX_LUT_CASES")
	if s == "" {
		t.Skip("optional trit_book_lut.py --go integration")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 128 {
		t.Fatal("invalid test count")
	}
	for i := range n {
		var h [6]uint32
		if err := binary.Read(os.Stdin, binary.LittleEndian, &h); err != nil {
			t.Fatal(i, err)
		}
		m, slots, dual := int(h[0]), int(h[1]), h[2] != 0
		if m < 1 || m > 4096 || h[3] > 16384 || h[3]%4 != 0 || h[4] > 2308 || h[5] > 258*h[0] {
			t.Fatal("invalid record")
		}
		b := make([]byte, 128*m)
		cmds := make([]uint32, h[3]/4)
		hints, want := make([]byte, h[4]), make([]byte, h[5])
		if _, err := io.ReadFull(os.Stdin, b); err != nil {
			t.Fatal(i, err)
		}
		if err := binary.Read(os.Stdin, binary.LittleEndian, cmds); err != nil {
			t.Fatal(i, err)
		}
		for _, buf := range [][]byte{hints, want} {
			if _, err := io.ReadFull(os.Stdin, buf); err != nil {
				t.Fatal(i, err)
			}
		}
		a := make([]int8, len(b))
		for j, x := range b {
			a[j] = int8(x)
		}
		if dual {
			for j, word := range cmds {
				x, y, z := word&511, (word>>9)&511, word>>23
				if (x|z)&1 != 0 || word&0x7c0000 != 0 {
					t.Fatal("dual word")
				}
				cmds[j] = x>>1 | y>>1<<9 | (y&1)<<19 | z>>1<<23
			}
		}
		tritLUTTestBody(t, a, slots, dual, cmds, hints, want)
	}
	if k, err := os.Stdin.Read(make([]byte, 1)); k != 0 || err != io.EOF {
		t.Fatal("trailing bytes")
	}
}
