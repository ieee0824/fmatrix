package fmatrix

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"testing"
)

func TestRow16(t *testing.T) {
	rng := rand.New(rand.NewPCG(500, 91))
	for _, s := range [][5]int{{68, 64, 7, 8, 64}, {261, 97, 15, 128, 32}, {97, 64*17 + 13, 9, 4, 64}, {301, 287, 13, 50, 96}, {137, 198, 16, 17, 31}, {251, 192, 17, 69, 64}} {
		m, k, n, rows, span := s[0], s[1], s[2], s[3], s[4]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range m {
			for j := range k {
				// Exact, unique tuples with independent 2-power coefficients.
				v := i%rows + 1
				if j%span != 0 {
					v = (i%rows*11+j)%31 - 15
				}
				scale := []float32{.5, -1, 2, -4}[(i/rows+j/span)%4]
				a[i*k+j] = float32(v) * scale
			}
		}
		for i := range b {
			b[i] = float32(rng.IntN(9) - 4)
		}
		d := Scaled(a, m, k, span)
		p, ok := d.PackRow16()
		if !ok {
			t.Fatal(s, "not compressed", d.Rows())
		}
		unpacked := make([]float32, len(a))
		p.Unpack(unpacked)
		for j, x := range a {
			if math.Float32bits(unpacked[j]) != math.Float32bits(x) {
				t.Fatalf("%v element %d: %08x != %08x", s, j, math.Float32bits(unpacked[j]), math.Float32bits(x))
			}
		}
		old, ok := d.AppendPi(nil)
		if !ok || p.Bytes() >= len(old) || p.Bytes()%4 != 0 {
			t.Fatal(s, p.Bytes(), len(old))
		}
		if raw, ok := d.AppendPiRow16([]byte{9}); !ok || raw[0] != 9 || !bytes.Equal(raw[1:], p.AppendTo(nil)) {
			t.Fatal(s)
		}
		both, left, ok := d.AppendPiRow16Combined([]byte{0, 1, 2}, b, n)
		bothOld, prior, origOK := d.AppendPiCombined([]byte{0, 1, 2}, b, n)
		if !ok || !origOK || left != p.Bytes() || int(binary.LittleEndian.Uint32(both[3:])) != left || !bytes.Equal(both[7:7+left], p.data) || !bytes.Equal(both[7+left:], bothOld[7+prior:]) {
			t.Fatal("unmatched payload", s)
		}
		var w DictionaryWorkspace
		c, ref := make([]float32, m*n), make([]float32, m*n)
		for i := range m {
			for l := range k {
				for j := range n {
					ref[i*n+j] += a[i*k+l] * b[l*n+j]
				}
			}
		}
		w.MulRow16(c, p, b, n)
		for i, x := range ref {
			if x != c[i] {
				t.Fatal(s, i, x, c[i])
			}
		}
		w.MulRow16(nil, p, nil, 0)
		if allocs := testing.AllocsPerRun(3, func() { w.MulRow16(c, p, b, n) }); allocs != 0 {
			t.Fatal(allocs)
		}
	}
}

func TestRow16Extremes(t *testing.T) {
	// A single representative with scales spanning the allowed exponent range.
	d := &Dictionary{m: 4, k: 2, groups: []group{{2, []float32{1, math.Float32frombits(1 << 31)}}}, codes: []code{{0, 1}, {0, math.Float32frombits(1 << 23)}, {0, math.Float32frombits(254 << 23)}, {0, -1}}, count: 1}
	p, ok := d.PackRow16()
	if !ok || p.Bytes() != 24 {
		t.Fatal(p)
	}
	a := make([]float32, 8)
	p.Unpack(a)
	for i, c := range d.codes {
		if a[2*i] != c.factor || math.Float32bits(a[2*i+1]) != ((math.Float32bits(c.factor)^0x80000000)&0x80000000) {
			t.Fatal(i)
		}
	}
	for _, v := range []float32{0, 3, math.Float32frombits(0x7f800000)} {
		d.codes[0].factor = v
		if _, ok := d.PackRow16(); ok {
			t.Fatal(v)
		}
	}
	d.codes[0] = code{0, 1}
	d.offsets = []uint32{0, 1}
	if _, ok := d.PackRow16(); ok {
		t.Fatal("patch")
	}
	d.offsets = nil
	d.groups[0] = group{1, make([]float32, 129)}
	if _, ok := d.PackRow16(); ok {
		t.Fatal("too many rows")
	}
	if _, ok := (&Dictionary{}).PackRow16(); ok {
		t.Fatal("empty")
	}
}
