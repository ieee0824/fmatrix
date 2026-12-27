package rowbits

import (
	"bytes"
	"math/bits"
	"strings"
	"testing"
)

// Include wraps through zero, antipodal pairs, tied gaps, and both
// directions of the eleven-state fold.
func sample(mask int) [8][3]byte {
	rows := [8][3]byte{
		{0, 64}, {1, 65}, {0, 127}, {63, 127},
		{44, 111}, {33, 34}, {123, 127}, {0, 1},
	}
	threes := [8][3]byte{
		{0, 42, 84}, {3, 64, 127}, {4, 54, 74}, {95, 99, 104},
		{4, 24, 74}, {0, 43, 86}, {0, 1, 2}, {0, 1, 127},
	}
	for i := range rows {
		if mask&(1<<i) != 0 {
			rows[i] = threes[i]
		}
	}
	return rows
}

// Test adapters call the exported APIs. The unused rows and bytes are zero.
func pack(size int, rows [8][3]byte) (out [19]byte, n int) {
	if size == 8 {
		return Encode8(rows)
	}
	b, n := Encode4([4][3]byte(rows[:4]))
	copy(out[:], b[:])
	return out, n
}

func unpack(size int, src []byte) (rows [8][3]byte, n int) {
	if size == 8 {
		return Decode8(src)
	}
	b, n := Decode4(src)
	copy(rows[:], b[:])
	return rows, n
}

func TestAllMasks(t *testing.T) {
	for _, size := range []int{4, 8} {
		for mask := 0; mask < 1<<size; mask++ {
			rows := sample(mask)
			clear(rows[size:])
			got, n := pack(size, rows)
			count := bits.OnesCount(uint(mask))
			var want, padding int
			if size == 4 {
				want = [...]int{7, 8, 9, 9, 10}[count]
				padding = [...]int{0, 1, 3, 0, 0}[count]
			} else {
				want = [...]int{14, 15, 16, 16, 17, 18, 18, 19, 19}[count]
				padding = [...]int{1, 0, 3, 0, 0, 2, 0, 0, 0}[count]
			}
			if n != want || !bytes.Equal(got[n:], make([]byte, len(got)-n)) {
				t.Fatalf("size %d mask %08b: n=%d want %d, data %x", size, mask, n, want, got)
			}

			// Concatenate at an odd offset and check both ends of every block.
			var buf [40]byte
			copy(buf[1:], got[:n])
			copy(buf[1+n:], got[:n])
			before := buf
			for end := 0; end <= 2*n; end++ {
				back, used := unpack(size, buf[1:1+end:1+end])
				if end < n {
					if used != 0 || back != [8][3]byte{} {
						t.Fatalf("size %d mask %08b: accepted %d/%d bytes", size, mask, end, n)
					}
				} else if used != n || back != rows {
					t.Fatalf("size %d mask %08b: rows %v, used %d, want %v, %d", size, mask, back, used, rows, n)
				}
			}
			if buf != before {
				t.Fatal("input changed")
			}
			for i := 0; i < padding; i++ {
				bad := got
				bad[n-1] |= 1 << i
				if _, used := unpack(size, bad[:n]); used != 0 {
					t.Fatalf("size %d mask %08b: accepted nonzero padding bit %d", size, mask, i)
				}
			}

			// Mutations can still describe a valid block, possibly a shorter
			// one. Such a prefix must re-encode byte-for-byte.
			for i := 0; i < 8*n; i++ {
				alt := got
				alt[i/8] ^= 1 << (i % 8)
				back, used := unpack(size, alt[:n:n])
				if used == 0 {
					continue
				}
				b, m := pack(size, back)
				if used > n || m != used || !bytes.Equal(b[:m], alt[:used]) {
					t.Fatalf("size %d mask %08b bit %d: noncanonical %x -> %x (%d/%d)", size, mask, i, alt, b, used, m)
				}
			}
		}
	}
}

func TestInvalidRows(t *testing.T) {
	badRows := [][3]byte{
		{}, {1, 0, 0}, {1, 1, 0}, {1, 2, 1}, {1, 2, 2}, {3, 2, 7},
		{128, 129, 0}, {0, 128, 0}, {0, 1, 128}, {0, 1, 255}, {255, 0, 0},
	}
	for _, size := range []int{4, 8} {
		if _, n := unpack(size, nil); n != 0 {
			t.Fatalf("size %d: accepted nil", size)
		}
		for _, row := range badRows {
			for pos := range size {
				rows := sample(0x55)
				rows[pos] = row
				if _, n := pack(size, rows); n != 0 {
					t.Fatalf("size %d: accepted %v at %d", size, row, pos)
				}
			}
		}
	}
}

// A bit string written by hand is independent of the production bit reader,
// the gap orientation rules, and the high digit packing.
func fromBits(t *testing.T, s string) []byte {
	t.Helper()
	var b []byte
	pos := 0
	for _, c := range s {
		switch c {
		case ' ', '\n', '\t':
			continue
		case '0', '1':
			if pos%8 == 0 {
				b = append(b, 0)
			}
			b[pos/8] |= byte(c-'0') << (7 - pos%8)
			pos++
		default:
			t.Fatalf("unexpected character %q", c)
		}
	}
	if pos%8 != 0 {
		t.Fatalf("incomplete bit string, %d bits", pos)
	}
	return b
}

func TestExamples(t *testing.T) {
	rows4 := [4][3]byte{{0, 42, 84}, {1, 65}, {4, 54, 74}, {95, 99, 104}}
	want4 := fromBits(t, "001 01111\n"+
		"0000000 10110 10110\n"+
		"0000001 111111\n"+
		"0000100 10001 10011\n"+
		"1011111 00011 00100")
	b4, n := Encode4(rows4)
	if !bytes.Equal(b4[:n], want4) {
		t.Fatalf("4 rows: %x want %x", b4[:n], want4)
	}
	if got, n := Decode4(want4); n != len(want4) || got != rows4 {
		t.Fatalf("4 rows: decoded %v in %d bytes", got, n)
	}

	rows8 := [8][3]byte{{0, 42, 84}, {1, 65}, {4, 54, 74}, {0, 1}, {0, 1}, {0, 1}, {0, 1}, {0, 1}}
	want8 := fromBits(t, "11 00000101 1100001\n"+
		"0000000 1001 1001\n"+
		"0000001 111111\n"+
		"0000100 1110 1100\n"+
		"0000000000000 0000000000000 0000000000000 0000000000000 0000000000000 000")
	b8, n := Encode8(rows8)
	if !bytes.Equal(b8[:n], want8) {
		t.Fatalf("8 rows: %x want %x", b8[:n], want8)
	}
	if got, n := Decode8(want8); n != len(want8) || got != rows8 {
		t.Fatalf("8 rows: decoded %v in %d bytes", got, n)
	}
}

func TestInvalidCodes(t *testing.T) {
	for _, tc := range []struct {
		size   int
		prefix string
	}{
		{4, "11110"}, {4, "11111"}, // reserved headers
		{4, "000 11011"}, {4, "011 11111"}, // trits >= 27
		{4, "1000 1000000 111111"},               // 64 -> 0, noncanonical tie
		{4, "1001 1010000 101111 011111"},        // tied largest gap, smaller start 0
		{4, "1001 0000000 111111 111111"},        // returns to start
		{8, "1011111"},                           // reserved header 95
		{8, "0000 1111001"}, {8, "0000 1111111"}, // base-11 pair >= 121
		{8, "11 00000000"}, {8, "11 00000111"}, {8, "11 11111100"},
		{8, "11 01111111"}, {8, "11 11111111"}, // reserved raw masks
	} {
		// Extend with zero bits so rejection cannot be caused by truncation.
		s := strings.ReplaceAll(tc.prefix, " ", "")
		s += strings.Repeat("0", 19*8-len(s))
		if out, n := unpack(tc.size, fromBits(t, s)); n != 0 || out != [8][3]byte{} {
			t.Fatalf("size %d: accepted %q, got %v in %d bytes", tc.size, tc.prefix, out, n)
		}
	}
}

// Consume a stream containing every mask in order. Compare four signed
// lanes added at the decoded positions with a dense, int32 reference.
func TestSignedProduct(t *testing.T) {
	var b [128][4]int8
	for col := range b {
		b[col] = [4]int8{-128, 127, int8(col*43 + 29), int8(col - 77)}
	}
	for _, size := range []int{4, 8} {
		var stream []byte
		for mask := 0; mask < 1<<size; mask++ {
			data, n := pack(size, sample(mask))
			stream = append(stream, data[:n]...)
		}
		for mask := 0; mask < 1<<size; mask++ {
			wantRows := sample(mask)
			rows, n := unpack(size, stream)
			if n == 0 {
				t.Fatalf("size %d mask %08b: invalid block", size, mask)
			}
			stream = stream[n:]
			for i, row := range rows[:size] {
				var dense [128]int32
				dense[wantRows[i][0]] = 1
				dense[wantRows[i][1]] = 1
				if mask&(1<<i) != 0 {
					dense[wantRows[i][2]] = 1
				}
				for lane := range 4 {
					v := int16(b[row[0]][lane]) + int16(b[row[1]][lane])
					if row[2] != 0 {
						v += int16(b[row[2]][lane])
					}
					var ref int32
					for col, a := range dense {
						ref += a * int32(b[col][lane])
					}
					if int32(v) != ref {
						t.Fatalf("size %d mask %08b row %d lane %d: got %d want %d", size, mask, i, lane, v, ref)
					}
				}
			}
		}
		if len(stream) != 0 {
			t.Fatalf("size %d: %d bytes left", size, len(stream))
		}
	}
}

func TestAllocs(t *testing.T) {
	for _, size := range []int{4, 8} {
		for mask := 0; mask < 1<<size; mask++ {
			rows := sample(mask)
			clear(rows[size:])
			if count := testing.AllocsPerRun(5, func() {
				buf, n := pack(size, rows)
				back, used := unpack(size, buf[:n])
				if used != n || back != rows {
					t.Fatal("round trip failed")
				}
			}); count != 0 {
				t.Fatalf("size %d mask %08b: %g allocations", size, mask, count)
			}
		}
	}
}
