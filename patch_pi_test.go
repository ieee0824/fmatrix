package fmatrix

import (
	"encoding/binary"
	"math"
	"testing"
)

// Reconstruct from the Pi's actual wire format independently of Mul.
func TestPiPatchRoundTrip(t *testing.T) {
	const m, k = 137, 129
	a := make([]float32, m*k)
	for i := 0; i < m; i++ {
		s := []float32{-2, 1, 4, -.5}[i%4]
		for j := 0; j < k; j++ {
			a[i*k+j] = s * float32(1+(i%3+j*7)%17)
		}
		if i%3 == 1 {
			a[i*k+(i*11)%128] += 0.03125
		}
	}
	p := Patch(a, m, k, 64)
	data, ok := p.AppendPiPatch([]byte{42})
	if !ok || data[0] != 42 || len(data) >= 4*m*k {
		t.Fatal(ok, len(data))
	}
	data = data[1:]
	get := func() uint32 { x := binary.LittleEndian.Uint32(data); data = data[4:]; return x }
	dlen := int(get())
	patches := len(data) - dlen
	if patches == 0 || patches%8 != 0 {
		t.Fatal("expected exceptions", patches)
	}
	reconstructed := make([]float32, m*k)
	for start := 0; start < k; {
		w, r := int(get()), int(get())
		book := make([]float32, w*r)
		for j := range book {
			book[j] = math.Float32frombits(get())
		}
		for i := 0; i < m; i++ {
			h := get()
			s := math.Float32frombits(h & 0xffff0000)
			index := int(h & 0xffff)
			for j := 0; j < w; j++ {
				reconstructed[i*k+start+j] = book[index*w+j] * s
			}
		}
		start += w
	}
	if len(data) != patches {
		t.Fatal(len(data), patches)
	}
	for len(data) > 0 {
		rc := get()
		reconstructed[int(rc>>16)*k+int(rc&65535)] += math.Float32frombits(get())
	}
	for j := range a {
		if math.Float32bits(a[j]) != math.Float32bits(reconstructed[j]) {
			t.Fatal(j, a[j], reconstructed[j])
		}
	}
	if _, ok := Compress(a, m, k, 32).AppendPiPatch(nil); ok {
		t.Fatal("regular dictionary passed as patch")
	}
}
