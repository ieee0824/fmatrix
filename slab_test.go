package fmatrix

import (
	"bytes"
	"testing"
)

func TestReductionSlabs(t *testing.T) {
	for _, d := range []int{4, 32, 64, 80, 96, 128, 160} {
		m, k, n := 12, 164, 40
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(i)
		}
		for i := range b {
			b[i] = float32(-i)
		}
		var left, right []byte
		for p := 0; p < k; p += d {
			end := min(p+d, k)
			var x []float32
			for i := range m {
				x = append(x, a[i*k+p:i*k+end]...)
			}
			panel, num, ok := AppendPiBatch(nil, x, b[p*n:end*n], m, end-p, n, BatchPanels4)
			if !ok {
				t.Fatal("panel")
			}
			left = append(left, panel[:num]...)
			right = append(right, panel[num:]...)
		}
		start := []byte{99}
		for _, layout := range []SlabLayout{SlabPanels, SlabWeights, SlabRows} {
			buf, num, ok := AppendPiSlabs(start, a, b, m, k, n, d, layout)
			if !ok || len(buf) != 1+4*(len(a)+len(b)) || buf[0] != 99 || num != len(left) {
				t.Fatal(d, layout)
			}
			if layout == SlabPanels && !bytes.Equal(buf[1:num+1], left) || layout != SlabRows && !bytes.Equal(buf[num+1:], right) {
				t.Fatal("bad order", d, layout)
			}
			if d == 64 && layout == SlabPanels {
				ref, _, _ := AppendPiPanel4(start, a, b, m, k, n, false)
				if !bytes.Equal(ref, buf) {
					t.Fatal("old panel4 wire compatibility")
				}
			}
		}
		for _, bad := range [][2]int{{0, 1}, {3, 2}, {64, 0}, {80, 4}} {
			got, num, ok := AppendPiSlabs(start, a, b, m, k, n, bad[0], SlabLayout(bad[1]))
			if ok || num != 0 || !bytes.Equal(got, start) {
				t.Fatal("bad request", bad)
			}
		}
	}
}
