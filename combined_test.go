package fmatrix

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"testing"
)

func TestCombined(t *testing.T) {
	rng := rand.New(rand.NewPCG(873, 111))
	for _, shape := range [][5]int{{64, 64, 7, 3, 64}, {150, 193, 17, 20, 32}, {300, 123, 8, 80, 32}, {96, 64*20 + 7, 11, 4, 64}, {200, 257, 19, 64, 128}} {
		m, k, n, rows, width := shape[0], shape[1], shape[2], shape[3], shape[4]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := 0; i < m; i++ {
			for j := 0; j < k; j++ {
				a[i*k+j] = float32(113*(i%rows) + j + 1)
			}
		}
		for i := range b {
			b[i] = rng.Float32()*2 - 1
		}
		d := Scaled(a, m, k, width)
		data, size, ok := d.AppendPiCombined([]byte{1, 2, 3}, b, n)
		if !ok || size != int(binary.LittleEndian.Uint32(data[3:])) {
			t.Fatal(shape, size, ok)
		}
		stream := data[7+size:]
		// Read the actual serialized descriptors. Reconstruct the right matrix
		// using only the wire data, m, k and n.
		det := data[7 : 7+size]
		get := func() int { v := binary.LittleEndian.Uint32(det); det = det[4:]; return int(v) }
		recovered := make([]float32, k*n)
		off := 0
		for p := 0; p < k; {
			var spans []int
			total, h := 0, 0
			for p+h < k && len(spans) < 16 {
				if total+int(binary.LittleEndian.Uint32(det[4:])) > 128 {
					break
				}
				w, r := get(), get()
				total += r
				spans = append(spans, w)
				h += w
				det = det[4*(r*w+m):]
			}
			for j := 0; j < n; j += 8 {
				col := min(8, n-j)
				row := p
				for _, span := range spans {
					for l := 0; l < span; l += 64 {
						var scratch [512]float32
						depth := min(64, span-l)
						off = decodePanel(scratch[:depth*col], stream, off)
						for z := 0; z < depth; z++ {
							copy(recovered[(row+l+z)*n+j:], scratch[z*col:(z+1)*col])
						}
					}
					row += span
				}
			}
			p += h
		}
		if off != len(stream) || len(det) != 0 {
			t.Fatal(off, len(stream), len(det))
		}
		for i := range b {
			if math.Float32bits(b[i]) != math.Float32bits(recovered[i]) {
				t.Fatal(shape, i)
			}
		}
	}
}
