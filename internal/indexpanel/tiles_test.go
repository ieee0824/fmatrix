package indexpanel

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTileSymbols(t *testing.T) {
	for shape := range 4 {
		for u := range 256 {
			word := tileCodes[shape*256+u]
			if word != tileSymbol(shape, u) {
				t.Fatalf("shape %d mask %02x", shape, u)
			}
			n := int(word >> 28)
			if n > 4 || n == 4 && shape != 3 {
				t.Fatal("count")
			}
			for base := 0; base <= 252-17; base++ {
				code := (word & 0x0fffffff) + uint32(base)*0x01010101
				for j := range n {
					if v := int(byte(code>>(8*j))) - base; v < 1 || v > 17 {
						t.Fatalf("offset %d, shape %d byte %d", base, shape, j)
					}
				}
			}
		}
	}
}

// Compute the per-shape symbol frequencies directly, without the nine
// shared histograms used by the packer. Exhaust all 1820 choices of the
// four positions with four groups. Break a tie towards the higher bits.
func tileReference(rows []byte) (want [16]byte, code uint32) {
	var masks [16][4]byte
	var costs [16][4]int
	m := len(rows) / 16
	for j := range 16 {
		for id, shape := range tileWidths {
			at := 0
			for _, w := range shape {
				if w == 0 {
					break
				}
				var counts [8]int
				for i := range m {
					counts[rows[16*i+j]>>at&(1<<w-1)]++
				}
				high := slices.Max(counts[:])
				masks[j][id] |= byte(slices.Index(counts[:], high) << at)
				costs[j][id] += m - high
				at += int(w)
			}
		}
	}
	best := 128*m + 1
	for a := 0; a < 13; a++ {
		for b := a + 1; b < 14; b++ {
			for c := b + 1; c < 15; c++ {
				for d := c + 1; d < 16; d++ {
					cost := 0
					var ids uint32
					for j, x := range costs {
						u := slices.Index(x[:3], slices.Min(x[:3]))
						if j == a || j == b || j == c || j == d {
							u = 3
						}
						ids |= uint32(u) << (2 * j)
						cost += x[u]
					}
					if cost < best || cost == best && ids > code {
						best, code = cost, ids
					}
				}
			}
		}
	}
	for j := range want {
		want[j] = masks[j][code>>(2*j)&3]
	}
	return
}

func TestTileChoice(t *testing.T) {
	rng := rand.New(rand.NewPCG(2908, 4664))
	for _, m := range []int{1, 2, 3, 17, 127, 128, 129, 4093, 12289} {
		rows := make([]byte, 16*m)
		for i := range rows {
			rows[i] = byte(rng.Uint32())
		}
		for _, mode := range []TileMode{TileChoose, TileExact} {
			actual, id := tilePlan(rows, m, mode)
			sample := rows
			if mode == TileChoose && m > 128 {
				sample = nil
				for j := range 128 {
					off := (2*j + 1) * m / 256
					sample = append(sample, rows[off*16:off*16+16]...)
				}
			}
			want, bits := tileReference(sample)
			if actual != want || bits != id {
				t.Fatalf("m=%d mode=%d got %x %08x expected %x %08x", m, mode, actual, id, want, bits)
			}
		}
	}
}

// The 53 rows exercise all lengths using the fixed shapes.
func tileWitness() []int8 {
	a := make([]int8, 53*128)
	for n := range 53 {
		i, id := 0, 0
		for j := range 16 {
			g := 0
			if j >= 12 {
				g = 3
			}
			for _, w := range tileWidths[g] {
				if w == 0 {
					break
				}
				if id < n {
					a[n*128+i] = 1
				}
				id++
				i += int(w)
			}
		}
	}
	return a
}

func TestTileProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(52, 128))
	for _, m := range []int{1, 2, 53, 127, 128, 129, 769} {
		raw := make([]int8, 128*m+1)
		a := raw[m&1:][:128*m]
		for i := range a {
			a[i] = int8(rng.IntN(2))
		}
		if m == 53 {
			copy(a, tileWitness())
		}
		if m == 1 {
			clear(a)
		}
		if m == 2 {
			for i := range a {
				a[i] = 1
			}
		}
		var coded, paired []byte
		for mode := TileFixed; mode <= TileOffsets; mode++ {
			p, err := PackTiles(a, m, 128, mode)
			if err != nil || p.WorkLen4()*4 != 2024 {
				t.Fatalf("pack %d %d %v", m, mode, err)
			}
			if m == 53 && mode == TileFixed {
				s := p.data[tileHeader:]
				for n := range m {
					if int(s[0]) != n {
						t.Fatal("missing length", n)
					}
					s = s[n+1:]
				}
				if len(s) != 0 {
					t.Fatal("tail bytes")
				}
			}
			if mode == TileChoose {
				coded = p.data
			}
			if mode == TileScalar && !bytes.Equal(p.data, coded) {
				t.Fatal("scalar")
			}
			if mode == TilePaired {
				paired = p.data
			}
			if mode == TileAhead && !bytes.Equal(p.data, paired) {
				t.Fatal("ahead")
			}
			if mode >= TilePaired {
				want := len(coded)
				if mode == TileOffsets {
					want += len(coded) - m - tileHeader
				}
				if p.Bytes() != want+want%2 || p.pad != want%2 {
					t.Fatal("packed size")
				}
			}
			for n := range 3 {
				right := make([]int8, 513)
				b := right[n&1:][:512]
				for j := range b {
					b[j] = int8(rng.Uint32())
					if n == 0 {
						b[j] = [...]int8{-128, 127, -1, 1}[j%4]
					}
					if n == 1 {
						b[j] = -128
					}
				}
				want := reference(a, b, m, 128)
				y, w := make([]int32, 4*m+2), make([]uint32, p.WorkLen4()+2)
				y[0], y[4*m+1] = 34, -1
				for i := range w {
					w[i] = 0xabcd1234
				}
				before := slices.Clone(p.data)
				if err = p.Mul4(y[1:1+4*m], b, w[1:]); err != nil || !slices.Equal(y[1:1+4*m], want) {
					t.Fatalf("wrong m=%d mode=%d right=%d err=%v", m, mode, n, err)
				}
				if w[0] != 0xabcd1234 || w[len(w)-1] != 0xabcd1234 || y[0] != 34 || y[4*m+1] != -1 || !bytes.Equal(before, p.data) {
					t.Fatal("mutated")
				}
				if n == 0 && testing.AllocsPerRun(4, func() { _ = p.Mul4(y[1:1+4*m], b, w) }) != 0 {
					t.Fatal("allocated")
				}
			}
		}
	}
}

func TestTileErrors(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = -1
		if _, e := PackTiles(a, 1, 128, TileChoose); e != ErrShape {
			t.Fatal("nonbinary")
		}
		a[i] = 0
	}
	if _, e := PackTiles(a, 1, 128, TileOffsets+1); e != ErrShape {
		t.Fatal("mode")
	}
	if _, e := PackTiles(a, 2, 64, TileFixed); e != ErrShape {
		t.Fatal("width")
	}
	if _, e := PackTiles(a, 0, 128, TileSample); e != ErrShape {
		t.Fatal("height")
	}
	var p *Tiles
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	p, e := PackTiles(a, 1, 128, TileChoose)
	if e != nil || binary.LittleEndian.Uint32(p.data[16:]) != 0xff000000 {
		t.Fatal("tie")
	}
	dst, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, tileWords)
	if p.Mul4(dst[:3], b, w) != ErrShape || p.Mul4(dst, b[:511], w) != ErrShape || p.Mul4(dst, b, w[:tileWords-1]) != ErrShape {
		t.Fatal("shape")
	}
}
