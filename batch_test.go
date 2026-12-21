package fmatrix

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestBatchInterleave(t *testing.T) {
	for _, dims := range [][3]int{{4, 4, 4}, {2, 8, 8}, {8, 96, 40}, {32, 8, 64}, {12, 64, 8}, {8, 320, 96}} {
		m, k, n := dims[0], dims[1], dims[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for j := range a {
			a[j] = float32(j - 33)
		}
		for j := range b {
			b[j] = float32(j + 1)
		}
		before := []byte{9, 8, 7}
		for _, l := range []BatchLayout{BatchPanels4, BatchRows4, BatchRows8} {
			out, left, ok := AppendPiBatch(before, a, b, m, k, n, l)
			if ok != ((l == BatchRows8 && m%2 == 0 && n%8 == 0) || (l != BatchRows8 && m%4 == 0 && n%4 == 0)) {
				t.Fatal(dims, l, ok)
			}
			if !ok {
				continue
			}
			if left != 4*m*k || len(out) != len(before)+4*k*(m+n) || !bytes.Equal(out[:3], before) {
				t.Fatal("sizes")
			}
			data := out[3:]
			at := func(j int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(data[4*j:])) }
			for j, v := range a {
				pos := j
				if l == BatchPanels4 {
					i := j / k
					pos = (i/4*4)*k + (j%k)*4 + i%4
				}
				if at(pos) != v {
					t.Fatal("left", dims, l, j)
				}
			}
			width := 4
			if l == BatchRows8 {
				width = 8
			}
			tr := make([]float32, n*k)
			for j, v := range b {
				i, col := j/n, j%n
				tr[col*k+i] = v
				if at(m*k+(col/width)*width*k+i*width+col%width) != v {
					t.Fatal("right", dims, l, j)
				}
			}
			if l == BatchRows8 && k%16 == 0 {
				p, ok := PackProjection(tr, n, k, FP32x8)
				if !ok || !bytes.Equal(p.AppendTo(nil), data[left:]) {
					t.Fatal("GEMV and GEMM layouts diverged")
				}
			}
		}
	}
}
func TestBatchReject(t *testing.T) {
	before := []byte{12}
	for _, d := range [][3]int{{0, 4, 8}, {4, 0, 8}, {4, 4, 0}, {3, 4, 8}, {4, 5, 8}, {4, 4, 5}, {4, 8193, 8}} {
		for _, l := range []BatchLayout{0, BatchPanels4, BatchRows4, BatchRows8, 255} {
			m, k, n := d[0], d[1], d[2]
			got, left, ok := AppendPiBatch(before, make([]float32, m*k), make([]float32, k*n), m, k, n, l)
			if ok || left != 0 || !bytes.Equal(got, before) {
				t.Fatal(d, l)
			}
		}
	}
	if _, _, ok := AppendPiBatch(nil, make([]float32, 15), make([]float32, 16), 4, 4, 4, BatchPanels4); ok {
		t.Fatal("short left")
	}
	if _, _, ok := AppendPiBatch(nil, make([]float32, 16), make([]float32, 16), 4, 4, 4, 255); ok {
		t.Fatal("layout")
	}
}
