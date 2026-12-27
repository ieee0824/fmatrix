//go:build !armprobe

package indexpanel

import (
	"bytes"
	"encoding/hex"
	"slices"
	"testing"
)

type streamTestCell struct {
	row, col, delta int
}

// Emit the old three-byte units without using the stream encoders.
func streamTestUnits(cells []streamTestCell) []byte {
	var d []byte
	for _, c := range cells {
		id, n := byte(c.col), c.delta
		if n < 0 {
			id |= 128
			n = -n
		}
		for range n {
			d = append(d, byte(c.row), byte(c.row>>8), id)
		}
	}
	return d
}

// Count from the uncompressed cells. For m <= 65535 the second skip
// first occurs at a delta of 65151, and no third skip is possible.
func streamTestSizes(cells []streamTestCell, k int) (words, rows int) {
	short, medium := 32, 2016
	if k > 64 {
		short, medium = 16, 1008
	}
	words, rows = 2*len(cells), len(cells)
	prev, next := 0, 0
	for len(cells) > 0 {
		t := cells[0].row
		n := 1
		for n < len(cells) && cells[n].row == t {
			n++
		}
		if t-prev >= 127 {
			words += 2
		}
		if t-prev >= 65151 {
			words += 2
		}
		rows++
		if n > 6 || t-next >= short {
			rows++
		}
		if n > 8 || t-next >= medium {
			rows += 2
		}
		prev, next = t, t+1
		cells = cells[n:]
	}
	return words, rows
}

func streamTestCheck(t *testing.T, k, m int, cells []streamTestCell) ([]byte, []byte) {
	t.Helper()
	d := streamTestUnits(cells)
	before := bytes.Clone(d)
	words := packPatchWords(d)
	if !bytes.Equal(d, before) {
		t.Fatal("word packer mutated input")
	}
	rows := packPatchRows(d, k)
	if !bytes.Equal(d, before) {
		t.Fatal("row packer mutated input")
	}
	w, r := streamTestSizes(cells, k)
	if len(words) != w || patchWordsBytes(d) != w || len(rows) != r || patchRowsBytes(d, k) != r {
		t.Fatalf("k=%d cells=%v: got lengths %d,%d measured %d,%d want %d,%d",
			k, cells, len(words), len(rows), patchWordsBytes(d), patchRowsBytes(d, k), w, r)
	}
	b := make([]int8, 4*k)
	for j := range k {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(37*j+19), int8(3*j*j-97*j)
	}
	start := make([]int32, 4*m)
	for i := range start {
		start[i] = int32(i%257) - 128
	}
	want := slices.Clone(start)
	for _, c := range cells {
		for j := range 4 {
			want[4*c.row+j] += int32(c.delta) * int32(b[4*c.col+j])
		}
	}
	got := make([]int32, 4*m)
	for _, test := range []struct {
		name  string
		data  []byte
		apply func([]int32, []int8, []byte)
	}{
		{"words", words, patchWordsGo},
		{"rows", rows, patchRowsGo},
		{"triples-indexed", d, func(dst []int32, b []int8, v []byte) { streamFix(dst, b, v, StreamLoad, StreamTriples) }},
		{"triples-signed", d, func(dst []int32, b []int8, v []byte) { streamFix(dst, b, v, StreamSigned, StreamTriples) }},
		{"words-native", words, func(dst []int32, b []int8, v []byte) { streamFix(dst, b, v, StreamSigned, StreamWords) }},
		{"rows-native", rows, func(dst []int32, b []int8, v []byte) { streamFix(dst, b, v, StreamSigned, StreamRows) }},
	} {
		copy(got, start)
		encoded := bytes.Clone(test.data)
		test.apply(got, b, test.data)
		if !bytes.Equal(encoded, test.data) {
			t.Fatalf("%s mutated encoded stream", test.name)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s k=%d row=%d lane=%d got %d want %d, cells=%v",
					test.name, k, i/4, i%4, got[i], want[i], cells)
			}
		}
	}
	return words, rows
}

func TestStreamPatchWire(t *testing.T) {
	for _, tc := range []struct {
		k, m        int
		cells       []streamTestCell
		words, rows string
	}{
		{
			64, 2084,
			[]streamTestCell{
				{0, 0, 1}, {0, 63, -2}, {1, 2, -1}, {33, 50, 2}, {66, 37, -2}, {2083, 0, -1},
			},
			"0000bf0182023241a5430efe80e0",
			"2000ff00421fb2c100e5ff23080040",
		},
		{
			128, 1043,
			[]streamTestCell{
				{0, 1, 1}, {0, 4, -2}, {0, 5, -1}, {0, 7, 2}, {0, 8, 2},
				{16, 0, -1}, {16, 127, 2}, {33, 127, -2}, {1042, 126, 1},
			},
			"0100840185000701080180207f01ff2306fe7ef0",
			"8101850784083f807fc101ffff1204007e",
		},
		{
			65, 1, []streamTestCell{{0, 64, 2}},
			"4001", "0140",
		},
		{
			128, 65535, []streamTestCell{{65534, 1, 2}},
			"ffff03fe0105", "fffeff0101",
		},
	} {
		words, rows := streamTestCheck(t, tc.k, tc.m, tc.cells)
		if hex.EncodeToString(words) != tc.words || hex.EncodeToString(rows) != tc.rows {
			t.Fatalf("wire k=%d got %x,%x want %s,%s", tc.k, words, rows, tc.words, tc.rows)
		}
	}
}

func TestStreamPatchBoundaries(t *testing.T) {
	for _, k := range []int{1, 63, 64, 65, 127, 128} {
		streamTestCheck(t, k, 1, nil)
		g := 32
		if k > 64 {
			g = 16
		}
		var cells []streamTestCell
		row := -1
		for i, n := range []int{1, 2, 5, 6, 7, 8, 9, k} {
			if n > k {
				continue
			}
			for j, gap := range []int{0, g - 1, g, 63*g - 1, 63 * g} {
				row += gap + 1
				for a := range n {
					delta := [4]int{1, -1, 2, -2}[(i+j+a)%4]
					cells = append(cells, streamTestCell{row, k - n + a, delta})
				}
			}
		}
		streamTestCheck(t, k, row+1, cells)
	}
	for _, gap := range []int{0, 126, 127, 128, 65023, 65024, 65150, 65151, 65534} {
		cells := []streamTestCell{{gap, 0, -2}, {gap, 127, 2}}
		if gap != 0 {
			cells = append([]streamTestCell{{0, 127, 1}}, cells...)
		}
		streamTestCheck(t, 128, gap+1, cells)
	}
}

func TestStreamPatchPairs(t *testing.T) {
	// Enumerate all signs and scales through six cells. Opposite signs
	// make the byte order disagree with the unsigned column order.
	var cells []streamTestCell
	for n := 1; n <= 6; n++ {
		row := 0
		for bits := 0; bits < 1<<(2*n); bits++ {
			for a := range n {
				col := 127 - (n-1-a)*25
				delta := [4]int{1, -1, 2, -2}[(bits>>(2*a))&3]
				cells = append(cells, streamTestCell{row, col, delta})
			}
			row++
		}
		streamTestCheck(t, 128, row, cells)
		cells = cells[:0]
	}
	// All -2 yields +32768 with a RHS lane of -128. The second row
	// has 127 doubles and a single: its long header ends in 0xff.
	for a := range 128 {
		cells = append(cells, streamTestCell{0, a, -2})
	}
	for a := range 128 {
		delta := 2
		if a == 127 {
			delta = -1
		}
		cells = append(cells, streamTestCell{1, a, delta})
	}
	_, rows := streamTestCheck(t, 128, 2, cells)
	if rows[3] != 254 || rows[132+3] != 255 {
		t.Fatalf("128-cell row controls %d,%d", rows[3], rows[132+3])
	}
}

func TestStreamPatchNoAlloc(t *testing.T) {
	for _, k := range []int{64, 65, 128} {
		d := streamTestUnits([]streamTestCell{
			{0, 0, -1}, {0, 1, 2}, {0, k - 1, -2}, {1, 3, 1}, {2030, 2, -2},
		})
		words, rows := packPatchWords(d), packPatchRows(d, k)
		b, dst := make([]int8, 4*k), make([]int32, 4*2031)
		b[0] = -128
		if got := testing.AllocsPerRun(10, func() {
			patchWordsGo(dst, b, words)
			patchRowsGo(dst, b, rows)
		}); got != 0 {
			t.Fatalf("k=%d patch allocations %g, want 0", k, got)
		}
	}
}
