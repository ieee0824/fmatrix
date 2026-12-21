package fmatrix

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmatrix/internal/fixture"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

type onceReader struct {
	a       []float32
	seen    []uint8
	maxRead int
}

func (b *onceReader) ReadAt(dst []byte, off int64) (int, error) {
	if off%4 != 0 || len(dst)%4 != 0 || off < 0 || off+int64(len(dst)) > 4*int64(len(b.a)) {
		return 0, io.EOF
	}
	b.maxRead = max(b.maxRead, len(dst))
	for i := range len(dst) / 4 {
		pos := int(off)/4 + i
		b.seen[pos]++
		binary.LittleEndian.PutUint32(dst[4*i:], math.Float32bits(b.a[pos]))
	}
	return len(dst), nil
}

func restoreConsensus(t *testing.T, p *PatchLeft, a []float32) {
	t.Helper()
	recovered := make([]float32, len(a))
	p.Unpack(recovered)
	for i, v := range a {
		if math.Float32bits(v) != math.Float32bits(recovered[i]) {
			t.Fatalf("m=%d k=%d bits=%d index %d got %08x want %08x", p.m, p.k, p.ReferenceBits(), i, math.Float32bits(recovered[i]), math.Float32bits(v))
		}
	}
	if cap(p.data) != p.Bytes() || p.Bytes() >= 4*len(a) {
		t.Fatal("retained capacity")
	}
	book, corr := p.split()
	if binary.LittleEndian.Uint32(p.data[4:]) != uint32(len(corr)/8) || len(book.data)%4 != 0 {
		t.Fatal("framing")
	}
	var last uint32
	for j := 0; j < len(corr); j += 8 {
		id := binary.LittleEndian.Uint32(corr[j:])
		if j != 0 && id <= last || int(id&65535) >= p.m || int(id>>16) >= p.k {
			t.Fatal("order or extent", j, id)
		}
		last = id
	}
}

func TestConsensusDiagonal(t *testing.T) {
	for _, tc := range []struct {
		m, k, n    int
		seed, salt uint64
	}{
		{131, 1088, 1, 2031, 33}, {255, 257, 19, 2011, 255*257 + 259},
		{256, 256, 7, 23, 17}, {129, 65, 8, 491, 717}, {515, 1025, 9, 2, 19},
		{127, 193, 11, 3041, 127*193 + 129},
	} {
		m, k, n := tc.m, tc.k, tc.n
		a, b := fixture.Diagonal(m, k, n, rand.New(rand.NewPCG(tc.seed, tc.salt)))
		p, ok := PackPatchConsensus(a, m, k, 64, 0)
		if !ok {
			t.Fatal(tc)
		}
		t.Log(tc, p.ReferenceBits(), p.Bytes(), p.Layout())
		if tc.seed == 2031 && p.ReferenceBits() != 8 {
			t.Fatal("spurious extra prototype")
		}
		for _, bits := range []int{0, 8, 16} {
			q, ok := PackPatchConsensus(a, m, k, 64, bits)
			if !ok {
				if bits != 8 || p.ReferenceBits() == 8 {
					t.Fatal(tc, bits)
				}
				continue
			}
			if bits != 0 && q.ReferenceBits() != bits {
				t.Fatal("wrong width")
			}
			if q.ReferenceBits() == p.ReferenceBits() && !bytes.Equal(q.data, p.data) {
				t.Fatal("nondeterministic")
			}
			restoreConsensus(t, q, a)
			reader := &onceReader{a: a, seen: make([]uint8, len(a))}
			s, e := ReadPatchConsensus(reader, m, k, 64, bits)
			if e != nil || !bytes.Equal(s.data, q.data) || reader.maxRead > 4*64 {
				t.Fatal(tc, e)
			}
			for _, v := range reader.seen {
				if v != 1 {
					t.Fatal("not a single read")
				}
			}
			prod, ok := q.PackRight(b, n)
			if !ok {
				t.Fatal("right")
			}
			c := make([]float32, m*n)
			var w DictionaryWorkspace
			w.MulPatchProduct(c, prod)
			for i := range m {
				for j := range n {
					var z int64
					for l := range k {
						z += int64(a[i*k+l]) * int64(b[l*n+j])
					}
					if c[i*n+j] != float32(z) {
						t.Fatal(tc, i, j, c[i*n+j], z)
					}
				}
			}
			done := slices.Clone(c)
			w.MulPatchLeft(c, q, b, n)
			if !slices.Equal(c, done) {
				t.Fatal("left-only product differs")
			}
		}
	}
}

func TestConsensusWideLast(t *testing.T) {
	// The ninth prototype is needed only after 16 narrow groups have
	// already been emitted. Test a true width transition and a scale limit.
	const m, k = 161, 17 * 48
	for _, reason := range []string{"nine", "scale", "signed zero", "all zero"} {
		a := make([]float32, m*k)
		for i := range m {
			for j := range k {
				v := float32(2 + j%5)
				if j >= 16*48 {
					switch reason {
					case "nine":
						v = float32((2*(i%9) + 1) * (1 + j%5))
					case "scale":
						if i == m-1 {
							v *= 256
						}
					case "signed zero":
						if j%2 == 0 {
							v = math.Float32frombits(uint32(i%2) << 31)
						}
					case "all zero":
						v = math.Float32frombits(uint32(i%2) << 31)
					}
				}
				a[i*k+j] = v
			}
		}
		p, ok := PackPatchConsensus(a, m, k, 48, 0)
		if !ok {
			t.Fatal(reason)
		}
		restoreConsensus(t, p, a)
		narrow := reason == "signed zero" || reason == "all zero"
		if p.narrow != narrow {
			t.Fatal(reason, p.Layout(), p.ReferenceBits())
		}
		if _, ok := PackPatchConsensus(a, m, k, 48, 8); ok != narrow {
			t.Fatal("force", reason)
		}
		if layout := p.Layout(); layout.Batches != 2 || layout.Groups != 17 || layout.References != m*17 {
			t.Fatal(reason, layout)
		}
	}
}

func TestConsensusReject(t *testing.T) {
	for _, v := range []float32{math.SmallestNonzeroFloat32, float32(math.NaN()), float32(math.Inf(-1))} {
		a := make([]float32, 128*64)
		a[100] = v
		if _, ok := PackPatchConsensus(a, 128, 64, 64, 0); ok {
			t.Fatal("invalid", v)
		}
	}
	for _, bits := range []int{1, 4, 24, -1} {
		if _, ok := PackPatchConsensus(make([]float32, 64), 8, 8, 8, bits); ok {
			t.Fatal(bits)
		}
	}
	if _, ok := PackPatchConsensus([]float32{1}, 1, 1, 1, 8); ok {
		t.Fatal("expanded instead of rejecting")
	}
	if _, ok := PackPatchConsensus(nil, 8, 8, 8, 0); ok {
		t.Fatal("shape")
	}
	if _, err := ReadPatchConsensus(nil, 8, 8, 8, 0); !errors.Is(err, ErrPatchEncoding) {
		t.Fatal(err)
	}
	if _, err := ReadPatchConsensus(bytes.NewReader(make([]byte, 256-1)), 8, 8, 8, 0); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
}

func TestConsensusIntervals(t *testing.T) {
	// Vary the compressed tag padding, batch boundaries, prototype
	// counts and signed zeros. Compare to the source a few rows at a time.
	r := rand.New(rand.NewPCG(873, 91))
	for step := 0; step < 75; step++ {
		m, w := 71+r.IntN(57), 1+r.IntN(69)
		k := w*(1+r.IntN(19)) + r.IntN(w)
		d := 1 + r.IntN(14)
		values := make([]float32, d*k)
		for j := range values {
			values[j] = float32(2*r.IntN(9) - 8)
		}
		a := make([]float32, m*k)
		for i := range m {
			for start := 0; start < k; start += w {
				base := r.IntN(d) * k
				s := []float32{1, -2, .25, 4, -.125}[r.IntN(5)]
				for j := start; j < min(k, start+w); j++ {
					a[i*k+j] = s * values[base+j]
				}
				if w >= 8 && r.IntN(8) == 0 {
					j := start + r.IntN(min(w, k-start))
					a[i*k+j] *= 1.5
				}
			}
		}
		p, ok := PackPatchConsensus(a, m, k, w, 0)
		if !ok {
			continue
		}
		restoreConsensus(t, p, a)
		out := make([]float32, 13*k)
		alloc := testing.AllocsPerRun(1, func() { p.UnpackRows(out, 7) })
		if alloc != 0 {
			t.Fatal("unexpected allocation", alloc)
		}
		for i := 0; i < m; i += 13 {
			z := out[:min(13, m-i)*k]
			p.UnpackRows(z, i)
			for j, v := range z {
				if math.Float32bits(v) != math.Float32bits(a[i*k+j]) {
					t.Fatal(step, i, j)
				}
			}
		}
		p.UnpackRows(nil, m)
	}
}

func TestConsensusLastGroupPromotion(t *testing.T) {
	// 45 distinct nonproportional rows per group, so only two
	// groups fit into one 128-row batch. Include exact power shifts.
	const m, k, w = 313, 128, 32
	a := make([]float32, m*k)
	for i := range m {
		for j := range k {
			n := i % 45
			a[i*k+j] = float32(1 + 2*n*(1+j%w))
		}
	}
	p, ok := PackPatchConsensus(a, m, k, w, 0)
	if !ok || p.narrow || p.Layout().Batches != 2 || p.Layout().MaxPrototypes != 45 {
		t.Fatal(ok, p)
	}
	restoreConsensus(t, p, a)
	for _, bad := range []struct{ first, size int }{{-1, k}, {m, k}, {0, 1}, {m - 1, 2 * k}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("bad interval", bad)
				}
			}()
			p.UnpackRows(make([]float32, bad.size), bad.first)
		}()
	}
}

func TestConsensusHashChains(t *testing.T) {
	// Every sampled position is 0 for all rows, while nonsampled
	// coordinates have many different exact patterns.
	const m, w = 128, 72
	a := make([]float32, m*w)
	for i := range m {
		for _, j := range []int{1, 2, 3, 25, 26, 27, 49, 50, 51} {
			a[i*w+j] = float32(2*(1+i%6) + j%4)
		}
	}
	p, ok := PackPatchConsensus(a, m, w, w, 8)
	if !ok || p.Layout().MaxPrototypes > 6 {
		t.Fatal("collision lost an entry", ok)
	}
	restoreConsensus(t, p, a)
}
