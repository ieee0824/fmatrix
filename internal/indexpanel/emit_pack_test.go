//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"fmatrix/internal/arbor"
)

func emitPackRecipe(d byte) arbor.Recipe {
	var r arbor.Recipe
	r[0], r[2], r[17] = d, 0x25, 0x80
	for j := range int(d) {
		r[arbor.Header+2*j+1] = byte(j + 1)
	}
	return r
}

// Golden tails from emit_scan.wire. Stage 1 emits 11 selectors, then
// two triples require 6 bytes. C must pad both gaps separately. Its last
// 7 selectors go right up to the downward-growing position stream.
func TestEmitPackWire(t *testing.T) {
	r := emitPackRecipe(127)
	packet := []byte{
		2, 0, 0, 5,
		0, 0, 3, 0,
		1, 0, 0, 0, 255,
		2, 0, 6, 0, 12, 90,
		3, 0, 4, 0, 14, 15, 16,
		5, 0, 1, 0, 33, 34, 35, 36, 37,
		2, 3, 2, 3, 2, 4, 5, 255,
		1, 0, 5, 0, 2,
		2, 0, 7, 0, 6, 255,
		4, 0, 2, 0, 2, 6, 7, 255,
	}
	before, raw := r, bytes.Clone(packet)
	for mode, golden := range []string{
		"ff0000000c5a0600000e0f1000000021222324250203020405ff00000200050006ff0700020607ff" +
			"0200007c007e007f03020100007b0400007d007e007f0300008005000200",
		"f8076000d0027000780080000801100118012001280100000203020405ff000010003000f807100030003800f807" +
			"0200000407000002050000010302010000050400000306000002000000010300000005000200",
	} {
		tail, err := hex.DecodeString(golden)
		if err != nil {
			t.Fatal(err)
		}
		want := append(before[:], tail...)
		var got []byte
		allocs := testing.AllocsPerRun(4, func() { got = encodeEmit(&r, packet, mode == 1) })
		if allocs != 1 || cap(got) != len(got) || !bytes.Equal(got, want) {
			t.Fatalf("mode %d allocations %g size %d/%d, got %x want %x", mode, allocs, len(got), cap(got), got, want)
		}
		if r != before || !bytes.Equal(packet, raw) {
			t.Fatal("modified inputs")
		}
	}
}

// Hashes of complete A and C layouts produced independently by the same
// Python reference. No corpus or external file is needed to run this test.
func TestEmitPackBounds(t *testing.T) {
	check := func(d byte, packet []byte, a, c string) {
		t.Helper()
		r := emitPackRecipe(d)
		for mode, digest := range []string{a, c} {
			out := encodeEmit(&r, packet, mode == 1)
			got := sha256.Sum256(out)
			if cap(out) != len(out) || hex.EncodeToString(got[:]) != digest {
				t.Fatalf("mode %d size %d/%d, got %x want %s", mode, len(out), cap(out), got, digest)
			}
		}
	}

	// All 129 widths and 16,384 rows. The first 63 groups have 256
	// rows each. The count byte 255 must widen before adding one.
	p := []byte{1, 0, 0, 192}
	for start := 0; start < 16256; start += 256 {
		n := min(16256-start, 256)
		p = append(p, 0, byte(n-1))
		for i := range n {
			p = binary.LittleEndian.AppendUint16(p, uint16(start+i))
		}
	}
	for width := 1; width <= 128; width++ {
		p = append(p, byte(width), 0)
		p = binary.LittleEndian.AppendUint16(p, uint16(16255+width))
		for j := range width {
			p = append(p, byte(j+1))
		}
	}
	check(0, p, "e796ec6cdc7a894f4d08af74c731ef8b1324ec98fbcba4d6c39f2e07343ca781",
		"c105d964b8ec454431bec20986f3e551788b6d2404b459b3e9b15bf07a3a07aa")

	// Stage zero followed by 256 single-command stages. All overwrite
	// position 255 immediately after its previous consumer.
	p = []byte{1, 1, 0, 1, 1, 0, 0, 0, 255}
	pos := 1
	for x := 2; x <= 4; x++ {
		for y := x + 1; y <= 128 && pos <= 256; y++ {
			p = append(p, 1, 1, byte(x), byte(y), 255, 1, 0, byte(pos), byte(pos>>8), 255)
			pos++
		}
	}
	check(127, p, "8edec7814cf0dce0e3b01fd879e89d393a8f163ade83595fcab0b3a031078389",
		"77ca9d700a91f364c151de469361bad2e605362ed317d2a97ea8d11b404a6563")

	// 231 disjoint-output commands and 23 more that overwrite y.
	p = []byte{1, 0, 254, 1}
	z := 25
	for x := 2; x < 23; x++ {
		for y := x + 1; y <= 23; y++ {
			p = append(p, byte(x), byte(y), byte(z))
			z++
		}
	}
	for y := 2; y <= 24; y++ {
		p = append(p, 1, byte(y), byte(y))
	}
	p = append(p, 1, 253)
	for i := range 254 {
		p = append(p, byte(i), 0, byte(i+2))
	}
	check(127, p, "11bdb7984a32fcc1f66c8cb1ede245f65b720418cdcbb7334fb8c46db747776e",
		"4a03271a77d541119b52cf2483d96d4058e915deb09452b4ffa0d3f248ada8d2")
}

// Put each width alone before another stage so C pays the possible two
// alignment bytes. At widths 127 and 128 the row bound is attained.
func TestEmitPackRatio(t *testing.T) {
	r := emitPackRecipe(127)
	for width := range 129 {
		p := []byte{2, 0, 0, 1, byte(width), 0, 0, 0}
		for i := range width {
			p = append(p, byte(i+1))
		}
		p = append(p, 1, 1, 2, 3, 255, 0, 0, 1, 0)
		// Dictionary, stage count, two stage/group headers, padded
		// second command and the position of the second (empty) row.
		const shared = arbor.Size + 2 + 8 + 4 + 2
		a := len(encodeEmit(&r, p, false)) - shared
		c := len(encodeEmit(&r, p, true)) - shared
		if a > c || 129*a < 65*c || width >= 127 && 129*a != 65*c {
			t.Fatalf("width %d A %d C %d", width, a, c)
		}
	}
}
