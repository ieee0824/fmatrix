package fmatrix

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"testing"
)

func TestPanel4Wire(t *testing.T) {
	rng := rand.New(rand.NewPCG(1427, 19))
	for _, s := range [][3]int{
		{1, 1, 1}, {3, 2, 5}, {7, 7, 9}, {4, 17, 33}, {40, 32, 65},
		{127, 63, 255}, {128, 64, 256}, {129, 65, 257}, {257, 97, 513},
		{3, 129, 11}, {8192, 1, 1}, {1, 8192, 1}, {1, 1, 8192},
	} {
		m, k, n := s[0], s[1], s[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, x := range [][]float32{a, b} {
			for i := range x {
				switch (i / 257) % 4 {
				case 0:
					x[i] = rng.Float32()*2 - 1
				case 1:
					x[i] = float32(rng.NormFloat64())
				case 2:
					x[i] = float32(rng.IntN(256) - 128)
				default:
					x[i] = math.Float32frombits(rng.Uint32())
				}
			}
			x[0] = math.Float32frombits(0x80000000)
		}
		for _, compact := range []bool{false, true} {
			prefix := []byte{3, 1, 5}
			out, left, ok := AppendPiPanel4(bytes.Clone(prefix), a, b, m, k, n, compact)
			if !ok || !bytes.Equal(out[:3], prefix) {
				t.Fatal(s)
			}
			out = out[3:]
			if compact {
				if int(binary.LittleEndian.Uint32(out)) != left {
					t.Fatal(s, "left length")
				}
				out = out[4:]
			}
			for side, encoded := range [][]byte{out[:left], out[left:]} {
				size, step := m, 128
				if side == 1 {
					size, step = n, 256
				}
				pos := 0
				for p := 0; p < k; p += 64 {
					d := min(64, k-p)
					even := (d + 1) &^ 1
					for start := 0; start < size; start += step {
						w := min(step, size-start)
						x := make([]float32, ((w+3)&^3)*even)
						if compact {
							pos = decodePanel(x, encoded, pos)
						} else {
							for l := range x {
								x[l] = math.Float32frombits(binary.LittleEndian.Uint32(encoded[pos:]))
								pos += 4
							}
						}
						for index, value := range x {
							l := index / 4 % even
							q := start + 4*(index/(4*even)) + index%4
							var want float32
							if l < d && q < size {
								if side == 0 {
									want = a[q*k+p+l]
								} else {
									want = b[(p+l)*n+q]
								}
							}
							if math.Float32bits(value) != math.Float32bits(want) {
								t.Fatalf("shape=%v compressed=%v side=%d q=%d k=%d got=%08x want=%08x", s, compact, side, q, p+l, math.Float32bits(value), math.Float32bits(want))
							}
						}
					}
				}
				if pos != len(encoded) {
					t.Fatal("trailing bytes", s, pos, len(encoded))
				}
			}
		}
	}
}

func TestPanel4BadShape(t *testing.T) {
	for _, s := range [][3]int{{1, 0, 1}, {1, -1, 1}, {1, 1, 2}, {2, 1, 1}, {1, 8193, 1}} {
		prefix := []byte{54}
		v := []float32{1}
		b, left, ok := AppendPiPanel4(prefix, v, v, s[0], s[1], s[2], true)
		if !bytes.Equal(b, prefix) || left != 0 || ok {
			t.Fatal(s)
		}
	}
}
