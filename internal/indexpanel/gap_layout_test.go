//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestGapLayout(t *testing.T) {
	// Include every possible pitch, even 0 (all nine groups in a
	// single 256-entry window). The scratch size is in 32-slot units.
	for pitch := 0; pitch <= 256; pitch++ {
		for size := 1; size <= 16; size++ {
			for _, dist := range []int{5 * pitch, 5*pitch + 32*size} {
				arg := uint32(gapPitch(dist))
				if arg+(arg<<2) != uint32(8*dist) {
					t.Fatal("pitch argument", pitch, size, dist)
				}
			}
		}
	}
	gen := rand.New(rand.NewPCG(75, 32))
	for trial := range 10000 {
		var sizes [9]int
		for i := range sizes {
			switch trial % 5 {
			case 0:
				sizes[i] = 256
			case 1:
				sizes[i] = 1 + gen.IntN(28)
			case 2:
				sizes[i] = 245 + gen.IntN(12)
			default:
				sizes[i] = 1 + gen.IntN(256)
			}
		}
		order := stripChoose(sizes[:], StripWeave)
		scratch := 1 + trial%16
		var header [relayHeader + 10*relayMeta]byte
		header[0], header[1] = 9|byte(scratch-1)<<4, 1
		binary.LittleEndian.PutUint16(header[2:], uint16(order.step))
		binary.LittleEndian.PutUint16(header[4:], uint16(order.end+17))
		header[6] = 17
		for j, i := range order.ids[:9] {
			h := relayHeader + j*relayMeta
			header[h+1], header[h+2] = byte(sizes[i]-1), order.offsets[j]
		}
		nineLayout(header[:], false)
		for kind := GapFront; kind <= GapAuto; kind++ {
			buf := header
			a := &NinePlan{mode: NinePipe, relay: RelayPlan{data: buf[:]}}
			plan, err := gapConvert(a, kind)
			if err != nil {
				t.Fatal(err)
			}
			tmp, start, span := gapBases(buf[:])
			stop := tmp + 32*scratch
			used := plan.WorkLen4() / 2
			donor := ninePos(buf[:], 9)
			if used != 32*scratch+order.end+17 || donor != used-17 || stop > donor {
				t.Fatal("capacity")
			}
			end := 0
			for j, i := range order.ids[:9] {
				pos := ninePos(buf[:], j)
				limit := pos + sizes[i]
				if end > pos || limit > donor || pos < stop && tmp < limit {
					t.Fatal("overlap", trial, kind, j)
				}
				end = limit
				expected := start + j*order.step + int(order.offsets[j])
				if j >= 5 {
					expected += span - 5*order.step
				}
				if expected != pos {
					t.Fatal("relative position", trial, kind, j)
				}
			}
			if kind == GapAuto && (span != 5*order.step) != (order.step == 256) {
				t.Fatal("gate")
			}
		}
	}
}

func TestGapProducts(t *testing.T) {
	gen := rand.New(rand.NewPCG(75, 33))
	for _, m := range []int{257, 258, 259, 260, 1021, 4096, 65536} {
		a := make([]int8, m*128)
		b := make([]int8, 512)
		for i := range b {
			b[i] = []int8{-128, 127, int8(gen.Uint32()), int8(gen.Uint32())}[i%4]
		}
		for i := range m {
			for j := range 9 {
				v := i
				if i >= 256 {
					v = gen.IntN(256)
				}
				if i == 256 {
					v = j % 2
				}
				for bit := range 8 {
					a[i*128+16+8*j+bit] = int8(v >> bit & 1)
				}
			}
			if i < 31 || i > 256 && i%4 == 1 {
				a[128*i+88] = 1
			}
		}
		want := relayDirect(a, b, m, 128)
		nine, err := PackNine(a, m, 128, 16, false, NinePipe)
		if err != nil {
			t.Fatal("product", m, err)
		}
		for kind := GapFront; kind <= GapAuto; kind++ {
			src := *nine
			src.relay.data = slices.Clone(nine.relay.data)
			p, err := gapConvert(&src, kind)
			if err != nil || p.WorkLen4() != nine.WorkLen4() || p.Bytes() != nine.Bytes() {
				t.Fatal("plan", err)
			}
			left := slices.Clone(p.relay.data)
			w := make([]uint32, p.WorkLen4()+2)
			dst := make([]int32, 4*m+2)
			for i := range w {
				w[i] = gen.Uint32()
			}
			w[0], w[len(w)-1], dst[0], dst[4*m+1] = 75, 76, -57, -67
			check := func() {
				if p.Mul4(dst[1:4*m+1], b, w[1:]) != nil || !slices.Equal(dst[1:4*m+1], want) {
					t.Fatal("answer", m, kind)
				}
				if w[0] != 75 || w[len(w)-1] != 76 || dst[0] != -57 || dst[4*m+1] != -67 || !slices.Equal(left, p.relay.data) {
					t.Fatal("guard")
				}
			}
			check()
			if m == 257 && testing.AllocsPerRun(4, check) != 0 {
				t.Fatal("allocations")
			}
			if p.Mul4(dst[1:4*m+1], b, w[:p.WorkLen4()-1]) != ErrShape {
				t.Fatal("short work accepted")
			}
		}
	}
	if (*GapPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	if _, err := gapConvert(nil, GapAuto); err != ErrShape {
		t.Fatal("nil plan")
	}
}
