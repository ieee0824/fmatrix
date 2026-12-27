//go:build !armprobe

package indexpanel

import (
	"bytes"
	"math/bits"
	"slices"
	"testing"
)

func TestStreamLineBlockMatching(t *testing.T) {
	// At offsets 60 and 121 we exercise the two-word boundary and column
	// 127. Independently enumerate every subset of run starts. Once fixed,
	// every common column outside the chosen runs can be kept.
	for _, offset := range []int{0, 60, 121} {
		set := func(mask int) (z lineBlockSet) {
			for ; mask != 0; mask &= mask - 1 {
				z.add(offset + bits.TrailingZeros(uint(mask)))
			}
			return z
		}
		for common := 0; common < 128; common++ {
			for runs := 0; runs < 16; runs++ {
				c, d := lineBlockIndependent(set(common), set(runs))
				best, bestCommon, valid := -1, -1, false
				for pick := runs; ; pick = (pick - 1) & runs {
					keep := common &^ (pick | pick<<1 | pick<<2 | pick<<3)
					nc := bits.OnesCount(uint(keep))
					n := nc + bits.OnesCount(uint(pick))
					if n > best || n == best && nc > bestCommon {
						best, bestCommon, valid = n, nc, false
					}
					if n == best && nc == bestCommon && c == set(keep) && d == set(pick) {
						valid = true
					}
					if pick == 0 {
						break
					}
				}
				if !valid {
					t.Fatalf("offset %d common %07b runs %04b: got %x %x, want (%d,%d)",
						offset, common, runs, c, d, best, bestCommon)
				}
			}
		}
	}
}

func checkStreamLineBlockValues(t *testing.T, lines [][]byte, k int, base cartVec) {
	t.Helper()
	var raw []byte
	for _, line := range lines {
		raw = append(raw, byte(len(line)))
		raw = append(raw, line...)
	}
	suffix := []byte{0xff, 1, 0, 0x80}
	input := append(bytes.Clone(raw), suffix...)
	original := bytes.Clone(input)
	b := make([]int8, 4*k)
	for j := 0; j < k; j++ {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(73*j+11), int8(31*j-128)
	}
	want := make([]uint32, len(lines)*2)
	for i, line := range lines {
		for lane := 0; lane < 4; lane++ {
			v := base[lane]
			for _, id := range line {
				x := int32(b[4*int(id&127)+lane])
				if id >= 128 {
					x = -x
				}
				v += x
			}
			want[2*i+lane/2] |= uint32(uint16(v)) << (16 * (lane % 2))
		}
	}
	for _, atoms := range []bool{false, true} {
		d := packLineBlocks(input, len(lines), atoms)
		if !bytes.Equal(input, original) {
			t.Fatal("encoder changed the ordinary lines or suffix")
		}
		if !atoms && len(d) != len(raw)-3*(len(lines)/4) {
			t.Fatal("wrong four-line mask length")
		}
		if !bytes.Equal(d, packLineBlocks(raw, len(lines), atoms)) {
			t.Fatal("encoder consumed the next table")
		}
		wire := append(bytes.Clone(d), suffix...)
		w := make([]uint32, len(want)+2)
		w[0], w[len(w)-1] = 0x12345678, 0x87654321
		got := w[1 : len(w)-1]
		left := lineBlocksGo(got, base, b, wire, atoms)
		if !bytes.Equal(left, suffix) || &left[0] != &wire[len(d)] {
			t.Fatalf("n=%d atoms=%v: wrong suffix %x", len(lines), atoms, left)
		}
		if w[0] != 0x12345678 || w[len(w)-1] != 0x87654321 || !slices.Equal(got, want) {
			t.Fatalf("n=%d k=%d atoms=%v: packed %x got %x want %x", len(lines), k, atoms, d, got, want)
		}
		for _, kind := range []StreamLines{StreamLoad, StreamSigned, StreamMask, StreamAtoms} {
			if len(lines) == 0 || kind == StreamMask && atoms || kind == StreamAtoms && !atoms {
				continue
			}
			feed := wire
			if kind < StreamMask {
				feed = input
			}
			clear(got)
			tail := streamFill(got, base, b, feed, kind)
			if len(tail) != len(suffix) || &tail[0] != &feed[len(feed)-len(suffix)] || !bytes.Equal(tail, suffix) ||
				!slices.Equal(got, want) || w[0] != 0x12345678 || w[len(w)-1] != 0x87654321 {
				t.Fatalf("native n=%d k=%d kind=%d got %x want %x", len(lines), k, kind, got, want)
			}
		}
		if left = lineBlocksGo(got, base, b, d[:len(d):len(d)], atoms); len(left) != 0 {
			t.Fatal("unexpected data after exact-sized table")
		}
	}
}

func TestStreamLineBlocks(t *testing.T) {
	// The example in table/STREAM.md, including a nonterminal column 0.
	raw := []byte{2, 7, 131, 0, 2, 128, 255, 1, 8}
	want := []byte{0x63, 0x87, 0x83, 0, 0xff, 0x88}
	if got := packLineBlocks(raw, 4, false); !bytes.Equal(got, want) {
		t.Fatalf("mask packing %x, want %x", got, want)
	}

	// Both signs, a run crossing 63/64, and the last valid run start.
	var lines [][]byte
	raw = nil
	for i := byte(0); i < 4; i++ {
		var line []byte
		if i == 0 {
			line = append(line, 0)
		}
		line = append(line, 5, 62+i, 124+i, 128+20, 128+87+i, 128+95+i)
		if i == 3 {
			line = append(line, 128+119)
		}
		lines = append(lines, line)
		raw = append(raw, byte(len(line)))
		raw = append(raw, line...)
	}
	want = []byte{0x81, 0x0f, 0x85, 0x94, 0x3e, 0xfc, 0x57, 0xdf, 0x80, 0xf7}
	if got := packLineBlocks(raw, 4, true); !bytes.Equal(got, want) {
		t.Fatalf("atom packing %x, want %x", got, want)
	}
	base := cartVec{-16384, 16256, 113, -53}
	checkStreamLineBlockValues(t, lines, 128, base)
	for mask := 0; mask < 256; mask++ {
		rows := make([][]byte, 4)
		for i := range rows {
			if mask&(1<<(2*i)) != 0 {
				rows[i] = append(rows[i], byte(8*i))
			}
			if mask&(2<<(2*i)) != 0 {
				rows[i] = append(rows[i], byte(128+8*i+3))
			}
		}
		checkStreamLineBlockValues(t, rows, 28, base)
	}

	var all, negative []byte
	for i := 0; i < 128; i++ {
		all = append(all, byte(i))
		negative = append(negative, byte(128+i))
	}
	lines = append(lines, all, all, all, all, negative, negative, negative, negative,
		all, nil, negative)
	for n := 0; n <= len(lines); n++ {
		checkStreamLineBlockValues(t, lines[:n], 128, base)
	}
	// A genuine conflict: keeping C_2 would preclude both D_1 and D_2.
	raw = []byte{2, 1, 2, 2, 2, 3, 3, 2, 3, 4, 3, 2, 4, 5}
	want = []byte{0x50, 4, 1, 130, 130, 130}
	if got := packLineBlocks(raw, 4, true); !bytes.Equal(got, want) {
		t.Fatalf("competing atoms %x, want %x", got, want)
	}
}

func TestStreamLineBlockWidths(t *testing.T) {
	var seed uint32 = 23
	for _, k := range []int{1, 2, 3, 4, 7, 62, 63, 64, 65, 66, 67, 124, 127, 128} {
		rows := make([][]byte, 19)
		for i := range rows {
			var neg []byte
			for j := 0; j < k; j++ {
				seed = seed*1664525 + 1013904223
				switch seed >> 30 {
				case 0, 1:
					rows[i] = append(rows[i], byte(j))
				case 2:
					neg = append(neg, byte(128+j))
				}
			}
			rows[i] = append(rows[i], neg...)
		}
		for n := 16; n <= len(rows); n++ {
			checkStreamLineBlockValues(t, rows[:n], k, cartVec{79, -35, 84, -101})
		}
	}
}

func TestStreamLineBlockAllocs(t *testing.T) {
	raw := []byte{2, 7, 128, 2, 7, 129, 2, 7, 130, 2, 7, 131, 1, 7}
	b, w := make([]int8, 32), make([]uint32, 10)
	for _, atoms := range []bool{false, true} {
		d := packLineBlocks(raw, 5, atoms)
		if a := testing.AllocsPerRun(10, func() {
			lineBlocksGo(w, cartVec{}, b, d, atoms)
		}); a != 0 {
			t.Fatalf("atoms=%v: %g allocations", atoms, a)
		}
	}
}
