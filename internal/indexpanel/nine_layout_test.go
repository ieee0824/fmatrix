//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
)

// Every pair of allowed cardinalities, independently of whether a
// particular left matrix yields them through the prefix selector.
func TestNineAxis(t *testing.T) {
	for l := 1; l <= 256; l++ {
		for r := 1; r <= 256; r++ {
			var d [relayHeader + 9*relayMeta]byte
			d[0] = 8
			h := relayHeader + 6*relayMeta
			d[h+1], d[h+relayMeta+1] = byte(r-1), byte(l-1)
			d[h+2], d[h+relayMeta+2] = byte(256-r), byte(256-l)
			d[h+2*relayMeta+1] = 255
			var shifts [9]byte
			shifts[6], shifts[7] = byte(256-r), byte(256-l)
			end := nineLayout(d[:], true)
			left, right, apex := ninePos(d[:], 7), ninePos(d[:], 6), nineBase(d[:], 6)
			if left+l != right || right+r > apex+256 || end != apex+512 || (d[h+relayMeta+2] != 0) != (l == 256 && r == 256) {
				t.Fatal("layout", l, r)
			}
			for i := 0; i < max(r, l); i++ {
				x, y := i%l, i%r
				row := [9]byte{6: byte(y) + shifts[6], 7: byte(x) + shifts[7], 8: 255}
				nineSigned(d[:], row[:], shifts)
				target := left + x
				if l == 256 && r == 256 && x == 0 {
					target = right
				}
				if apex+int(row[6]) != right+y || apex-int(row[7]) != target || row[8] != 255 {
					t.Fatal("address", l, r, x, y)
				}
			}
		}
	}
}

func TestNinePackedWords(t *testing.T) {
	g := rand.New(rand.NewPCG(74, 24))
	for pitch := 0; pitch <= 256; pitch++ {
		src, dst := make([]byte, 9*259), make([]byte, 12*259)
		for j := range src {
			src[j] = byte(g.Uint32())
			if j < 9 || j >= 9*258 {
				src[j] = 255
			}
			if j >= 9 && j < 18 {
				src[j] = 0
			}
		}
		var d [4]byte
		binary.LittleEndian.PutUint16(d[2:], uint16(pitch))
		for mode := NineTriple; mode <= NinePipe; mode++ {
			nineWide(dst, src, pitch, mode == NineTriple)
			p := NinePlan{relay: RelayPlan{data: d[:]}, mode: mode}
			for i := range 259 {
				w := dst[12*i : 12*i+12]
				if (w[7]&128 != 0) != (i == 258) {
					t.Fatal("stop bit", i, pitch, mode)
				}
				for j, idx := range p.decode(w) {
					if idx != j*pitch+int(src[9*i+j]) {
						t.Fatal("word", mode, pitch, i, j, idx)
					}
				}
			}
		}
	}
}
