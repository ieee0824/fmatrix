package fmatrix

import (
	"bytes"
	"encoding/binary"
	"fmatrix/internal/fixture"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestByteReferences(t *testing.T) {
	for raw := range 256 {
		row, scale := localCode(byte(raw))
		negative := raw >= 128
		pow := math.Ldexp(1, ((raw>>3)&15)-8)
		if negative {
			pow = -pow
		}
		if row != raw%8 || float64(scale) != pow {
			t.Fatal(raw, row, scale)
		}
		if got, ok := byteCode(row, scale); !ok || int(got) != raw {
			t.Fatal(raw, got)
		}
	}
	for _, x := range []float32{0, .001, 1.5, 1.0 / 512, 256, -256, float32(math.NaN()), float32(math.Inf(1))} {
		if _, ok := byteCode(0, x); ok {
			t.Fatal(x)
		}
	}
	for _, row := range []int{-1, 8, 100} {
		if _, ok := byteCode(row, 1); ok {
			t.Fatal(row)
		}
	}
}

// Independent integer dot products check how the compact input is used.
// Include short K groups, the 16-group transition, tails, and padding.
func TestPatch8Diagonal(t *testing.T) {
	same := func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }
	for _, shape := range [][3]int{{128, 64, 1}, {130, 128, 7}, {129, 192, 8}, {127, 256, 9},
		{130, 1024, 17}, {131, 1088, 21}, {133, 2048 + 64, 32}, {512, 512, 11}} {
		m, k, n := shape[0], shape[1], shape[2]
		a, b := fixture.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, uint64(m*k+n))))
		d := Patch(a, m, k, 64)
		q, ok := d.PackPatch16(b, n)
		if !ok {
			t.Fatal("16-bit", shape)
		}
		p, ok := d.PackPatch8(b, n)
		if !ok {
			t.Fatal("8-bit", shape)
		}
		x, y := make([]float32, len(a)), make([]float32, len(b))
		if a := testing.AllocsPerRun(3, func() { p.Unpack(x, y) }); a != 0 {
			t.Fatal("unpack", a)
		}
		if !slices.EqualFunc(a, x, same) || !slices.EqualFunc(b, y, same) {
			t.Fatal("changed inputs", shape)
		}
		if !bytes.Equal(p.data[p.LeftBytes():], q.data[q.LeftBytes():]) ||
			!bytes.Equal(p.AppendTo([]byte{3})[1:], p.data) || p.LeftBytes() >= q.LeftBytes() {
			t.Fatal("different right or not smaller", shape)
		}
		first := []byte{11, 12, 13}
		raw, used, ok := d.AppendPiPatch8(first, b, n, false)
		if !ok || used != p.LeftBytes() || !bytes.Equal(raw[:3], first) ||
			!bytes.Equal(raw[3:3+used], p.data[:used]) || len(raw) != 3+used+4*k*n {
			t.Fatal("raw", shape)
		}
		for i, v := range b {
			if binary.LittleEndian.Uint32(raw[3+used+4*i:]) != math.Float32bits(v) {
				t.Fatal(i)
			}
		}
		out, ref := make([]float32, m*n), make([]float32, m*n)
		for i := range m {
			for j := range n {
				sum := 0
				for l := range k {
					sum += int(a[i*k+l]) * int(b[l*n+j])
				}
				ref[i*n+j] = float32(sum)
			}
		}
		clear(a)
		clear(b)
		clear(d.codes)
		w := new(DictionaryWorkspace)
		if a := testing.AllocsPerRun(3, func() { w.MulPatch8(out, p) }); a != 0 {
			t.Fatal("mul", a)
		}
		if !slices.Equal(out, ref) {
			t.Fatal("incorrect product", shape)
		}
	}
}

func TestPatch8ArbitraryWidths(t *testing.T) {
	const m, k, n = 137, 193, 21
	rng := rand.New(rand.NewPCG(122, 937))
	proto := make([]float32, 4*k)
	for i := range proto {
		proto[i] = rng.Float32()*.5 + .5
	}
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for j := range k {
			v := proto[(i%4)*k+j] * [...]float32{1, -2, .5, -4}[i/4%4]
			if i > 16 && i == j {
				v = math.Nextafter32(v, 0)
			}
			a[i*k+j] = v
		}
	}
	for i := range b {
		b[i] = float32(rng.NormFloat64())
	}
	b[0] = math.Float32frombits(0x80000000)
	for _, width := range []int{32, 48, 64, 73, 193} {
		d := Patch(a, m, k, width)
		p, ok := d.PackPatch8(b, n)
		if !ok {
			t.Fatal(width)
		}
		q, ok := d.PackPatch16(b, n)
		if !ok {
			t.Fatal(width)
		}
		x, y := make([]float32, m*k), make([]float32, k*n)
		p.Unpack(x, y)
		same := func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) }
		if !slices.EqualFunc(x, a, same) || !slices.EqualFunc(y, b, same) {
			t.Fatal("unpack", width)
		}
		out, ref := make([]float32, m*n), make([]float32, m*n)
		w := new(DictionaryWorkspace)
		w.MulPatch16(ref, q)
		w.MulPatch8(out, p)
		for i, v := range out {
			if math.Abs(float64(v-ref[i])) > 2e-5*(1+math.Abs(float64(ref[i]))) {
				t.Fatal("product", width, i, v, ref[i])
			}
		}
	}
}

func TestPatch8Limits(t *testing.T) {
	flat := &Dictionary{m: 1, k: 1, groups: []group{{width: 1, rows: []float32{1}}}, codes: []code{{0, 256}}, offsets: []uint32{0, 1}}
	dst := []byte{1, 2, 3}
	for _, bad := range []string{"range", "count", "size", "shape", "index"} {
		d := &Dictionary{m: flat.m, k: flat.k, groups: flat.groups, codes: flat.codes, offsets: flat.offsets}
		b := []float32{1}
		switch bad {
		case "count":
			d.groups = []group{{width: 1, rows: make([]float32, 9)}}
			d.codes = []code{{0, 1}}
		case "size":
			d.offsets = nil
		case "shape":
			b = nil
		case "index":
			d.codes = []code{{1, 1}}
		}
		if x, used, ok := d.AppendPiPatch8(dst, b, 1, true); ok || used != 0 || !bytes.Equal(x, dst) {
			t.Fatal(bad)
		}
	}
	if _, ok := flat.PackPatch16([]float32{1}, 1); !ok {
		t.Fatal("16-bit should fit")
	}
}
