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
	clear(x)
	clear(y)
	if alloc := testing.AllocsPerRun(2, func() { p.Unpack(x, y) }); alloc != 0 {
		t.Fatalf("unpack allocations: %g", alloc)
	}
	if !slices.EqualFunc(x, a, equalBits) || !slices.EqualFunc(y, b, equalBits) {
		t.Fatal("Unpack changed input bits")
	}
}

func TestPatch16FloatCorrections(t *testing.T) {
	const m, k, n = 155, 193, 23
	for _, width := range []int{32, 64, 73, 193} {
		rng := rand.New(rand.NewPCG(83, uint64(width)))
		bases := make([]float32, k*4)
		for i := range bases {
			bases[i] = .5 + rng.Float32()*.5
			if i%53 == 0 {
				bases[i] = math.Float32frombits(0x80000000)
			}
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range m {
			s := [...]float32{.125, -.5, 2, -8, 32}[rng.IntN(5)]
			for j := range k {
				v := s * bases[(i%4)*k+j]
				if i >= 16 && v != 0 && j == (i*43)%k {
					v = math.Nextafter32(v, 0)
				}
				a[i*k+j] = v
			}
		}
		for i := range b {
			b[i] = float32(rng.NormFloat64())
		}
		b[0], b[len(b)-1] = math.Float32frombits(0x80000000), 0
		p, ok := Patch(a, m, k, width).PackPatch16(b, n)
		if !ok || binary.LittleEndian.Uint32(p.data[4:]) == 0 {
			t.Fatal("no float corrections", width)
		}
		checkPatch16Wire(t, p, a, b)
		c := make([]float32, m*n)
		new(DictionaryWorkspace).MulPatch16(c, p)
		for i := range m {
			for j := range n {
				var sum, norm float64
				for q := range k {
					v := float64(a[i*k+q]) * float64(b[q*n+j])
					sum += v
					norm += math.Abs(v)
				}
				if err := math.Abs(float64(c[i*n+j])-sum) / norm; !(err <= 2e-5) {
					t.Fatalf("width %d cell (%d,%d) relative to sum of magnitudes: %g", width, i, j, err)
				}
			}
		}
		for _, wrong := range []bool{false, true} {
			func() {
				defer func() {
					if recover() == nil {
						t.Fatal("accepted incorrect output lengths")
					}
				}()
				if wrong {
					p.Unpack(a[:len(a)-1], b)
				} else {
					p.Unpack(a, b[:len(b)-1])
				}
			}()
		}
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
