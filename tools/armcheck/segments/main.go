// Command segments emits only deterministic synthetic FMS1 records and
// independent uncompressed integer dot products for the ARMv6 guest.
package main

import (
	"bytes"
	"encoding/binary"
	"fmatrix/lowbit"
	"math"
	"math/rand/v2"
	"os"
)

type image struct {
	bytes.Buffer
	n uint32
}

func (w *image) word(v int) { _ = binary.Write(&w.Buffer, binary.LittleEndian, uint32(v)) }

func (w *image) add(m, k, count, kind int) {
	r := rand.New(rand.NewPCG(0x13045+uint64(m), uint64(k*971+kind)))
	q := make([]int8, m*k)
	for i := range q {
		q[i] = int8(r.IntN(15) - 7)
		if kind == 2 {
			q[i] = 7
		}
	}
	var groups []lowbit.Segment
	for row := 0; row < m; row += 8 {
		for start := 0; start < k; {
			code := r.IntN(6)
			if kind == 1 {
				code = len(groups) % 16
			}
			if kind == 2 {
				code = 15
			}
			s := lowbit.Segment{Width: 16 << code}
			for j := range 8 {
				s.Scale[j] = float32(1+r.IntN(103)) / 83
				if kind == 1 && j < 4 {
					s.Scale[j] = 0
				}
			}
			groups = append(groups, s)
			start += s.Width
		}
	}
	op, err := lowbit.PackSegments(q, m, k, groups)
	if err != nil {
		panic(err)
	}
	w.n++
	w.word(int(op.Bytes()) + 20)
	w.word(count)
	if _, err = op.WriteTo(&w.Buffer); err != nil {
		panic(err)
	}
	for trial := range count {
		x := make([]int8, k)
		for i := range x {
			x[i] = int8(r.Uint32())
			if kind == 2 {
				x[i] = -128
			}
			if trial == 1 {
				x[i] = 127
			}
			if trial == 2 {
				x[i] = -128
			}
			w.WriteByte(byte(x[i]))
		}
		for w.Len()%4 != 0 {
			w.WriteByte(0)
		}
		result := make([]float32, m)
		if err := op.MulVec(result, x); err != nil {
			panic(err)
		}
		t := 0
		for row := 0; row < m; row += 8 {
			var y [8]float32
			for start := 0; start < k; {
				g := groups[t]
				end := min(start+g.Width, k)
				for a := range min(8, m-row) {
					var dot int64
					for j := start; j < end; j++ {
						dot += int64(q[(row+a)*k+j]) * int64(x[j])
					}
					y[a] += float32(float32(dot) * g.Scale[a])
				}
				start = end
				t++
			}
			for a := range min(8, m-row) {
				bits := math.Float32bits(y[a])
				if bits != math.Float32bits(result[row+a]) {
					panic("host mismatch")
				}
				w.word(int(bits))
			}
		}
	}
}
func main() {
	var w image
	for _, k := range []int{1, 3, 15, 16, 17, 31, 32, 79, 96, 255, 511, 512, 784, 1023, 1280, 4095, 4096, 4480} {
		for _, m := range []int{1, 8, 17, 64} {
			w.add(m, k, 4, 0)
		}
	}
	// Single-element tails carry all four bits via signed zeros.
	w.add(128, 1, 3, 1)
	w.add(384, 4480, 4, 0)
	// Packed prefix sums wrap several times, but both actual digit
	// dot products remain in the signed 32-bit range.
	w.add(8, 1<<19, 1, 2)
	for _, v := range []uint32{0x31534d51, uint32(w.Len() + 12), w.n} {
		if err := binary.Write(os.Stdout, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	if _, err := w.WriteTo(os.Stdout); err != nil {
		panic(err)
	}
}
