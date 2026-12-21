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

// Inspect the wire format independently of the product. In particular,
// an output match alone is not proof of bit-exact input compression.
func checkPatch16Wire(t *testing.T, p *Patch16, a, b []float32) {
	t.Helper()
	le := binary.LittleEndian
	m, k, n := p.m, p.k, p.n
	end := 8 + int(le.Uint32(p.data))
	total := int(le.Uint32(p.data[4:]))
	if end+8*total != p.LeftBytes() || p.Bytes() != len(p.AppendTo(nil)) {
		t.Fatal("inconsistent lengths")
	}
	flat := Row16{m, k, p.data[8:end]}
	x, y := make([]float32, m*k), make([]float32, k*n)
	flat.Unpack(x)
	var last uint32
	for j := 0; j < total; j++ {
		at := p.data[end+8*j:]
		id := le.Uint32(at)
		if j > 0 && id <= last {
			t.Fatalf("unsorted %x after %x", id, last)
		}
		last = id
		x[int(id&65535)*k+int(id>>16)] += math.Float32frombits(le.Uint32(at[4:]))
	}
	pos := p.LeftBytes()
	var batch rowBatch
	for rest, start := flat.data, 0; len(rest) > 0; {
		rest = batch.read(rest, m)
		for j := 0; j < n; j += 8 {
			w := min(8, n-j)
			first := start
			for _, g := range batch.groups[:batch.num] {
				for q := 0; q < g.width; q += 64 {
					d := min(64, g.width-q)
					tmp := make([]float32, d*w)
					pos = decodePanel(tmp, p.data, pos)
					for z := 0; z < d; z++ {
						copy(y[(first+z)*n+j:], tmp[z*w:(z+1)*w])
					}
					first += d
				}
			}
		}
		start += batch.depth
	}
	if pos != len(p.data) {
		t.Fatal(pos, len(p.data))
	}
	equalBits := func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) }
	if !slices.EqualFunc(x, a, equalBits) || !slices.EqualFunc(y, b, equalBits) {
		t.Fatal("input changed")
	}
}

func TestPatch16Product(t *testing.T) {
	for _, shape := range [][4]int{{256, 256, 256, 64}, {199, 67, 19, 64}, {137, 1101, 11, 64}, {143, 263, 65, 79}, {149, 271, 1, 31}, {141, 65, 17, 65}} {
		m, k, n, width := shape[0], shape[1], shape[2], shape[3]
		rng := rand.New(rand.NewPCG(2011, uint64(m*k+n)))
		a, b := fixture.Diagonal(m, k, n, rng)
		if width != 64 {
			for i := 0; i < m; i++ {
				for j := 0; j < k; j++ {
					a[i*k+j] = float32((i%5 + 1) * (j%9 + 3))
				}
				if i%5 == 1 {
					a[i*k+(i*17)%k] += .125
				}
			}
		}
		d := Patch(a, m, k, width)
		p, ok := d.PackPatch16(b, n)
		if !ok || p.Bytes() >= 4*k*(m+n) || binary.LittleEndian.Uint32(p.data[4:]) == 0 {
			t.Fatalf("%v ok=%t groups=%d", shape, ok, d.Groups())
		}
		checkPatch16Wire(t, p, a, b)
		prefix := []byte{3, 2, 1}
		for _, compact := range []bool{false, true} {
			packet, size, ok := d.AppendPiPatch16(bytes.Clone(prefix), b, n, compact)
			if !ok || size != p.LeftBytes() || !bytes.Equal(packet[:3], prefix) || !bytes.Equal(packet[3:3+size], p.data[:size]) {
				t.Fatal(shape, compact)
			}
			if compact {
				if !bytes.Equal(packet, p.AppendTo(bytes.Clone(prefix))) {
					t.Fatal("bad compact B")
				}
			} else {
				if len(packet) != 3+size+len(b)*4 {
					t.Fatal("raw length")
				}
				for i, v := range b {
					if binary.LittleEndian.Uint32(packet[3+size+4*i:]) != math.Float32bits(v) {
						t.Fatal("raw B", i)
					}
				}
			}
		}
		want, got := make([]float32, m*n), make([]float32, m*n)
		Blocked(want, a, b, m, k, n)
		clear(a)
		clear(b)
		var work DictionaryWorkspace
		if v := testing.AllocsPerRun(2, func() { work.MulPatch16(got, p) }); v != 0 {
			t.Fatalf("allocs=%v", v)
		}
		if !slices.Equal(got, want) {
			t.Fatal(shape, "incorrect product")
		}
	}
}

func TestPatch16Ineligible(t *testing.T) {
	a := make([]float32, 128*64)
	b := make([]float32, 64*7)
	for i := range a {
		a[i] = float32(1 + i%64)
	}
	for i := range b {
		b[i] = float32(i)
	}
	d := Patch(a, 128, 64, 64)
	p, ok := d.PackPatch16(b, 7)
	if !ok || binary.LittleEndian.Uint32(p.data[4:]) != 0 {
		t.Fatal("empty residuals")
	}
	checkPatch16Wire(t, p, a, b)
	if _, ok := d.PackPatch16(b[:4], 7); ok {
		t.Fatal("bad shape")
	}
	if _, ok := Compress(a, 128, 64, 64).PackPatch16(b, 7); ok {
		t.Fatal("requires patch input")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("bad output shape")
		}
	}()
	new(DictionaryWorkspace).MulPatch16(nil, p)
}
