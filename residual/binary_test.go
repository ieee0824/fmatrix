package residual

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

func TestBinary(t *testing.T) {
	for _, o := range []Options{{}, {1, 1}, {2, 5}} {
		const m, k, n = 5, 4, 7
		a := []float32{5, 5, 3, 2, 3, 3, 2, 1, 1, 1, 0, 0, 5, 3, 1, 1, 2, 2, 2, 1}
		b := make([]float32, k*n)
		for i := range b {
			b[i] = float32(i%5 - 2)
		}
		for _, graph := range []bool{false, true} {
			p := must(t, a, b, m, k, n, o)
			if graph {
				var err error
				p, _, err = Optimize(a, b, m, k, n, Search{Rows: Graph{Signed: true}, Cols: Graph{Signed: true}, Sweeps: 3})
				if err != nil {
					t.Fatal(err)
				}
			}
			data, err := p.MarshalBinary()
			if err != nil || len(data) != int(p.fileSize()) {
				t.Fatal(err)
			}
			q, err := Parse(data)
			if err != nil || q.Stats() != p.Stats() {
				t.Fatal(err)
			}
			encoded, err := q.MarshalBinary()
			if err != nil || !bytes.Equal(data, encoded) {
				t.Fatal("noncanonical round trip")
			}
			clear(data)
			checkPlan(t, q, a, b, true)
		}
	}
}

func TestRejectEncoding(t *testing.T) {
	p := must(t, []float32{1, 2, 3, 4}, []float32{1, 2, 3, 4}, 2, 2, 2, Options{1, 1})
	data, _ := p.MarshalBinary()
	bad := func(v []byte) {
		t.Helper()
		if p, err := Parse(v); p != nil || err != ErrEncoding {
			t.Fatalf("accepted damaged file of %d bytes", len(v))
		}
	}
	for i := range data {
		bad(data[:i])
	}
	bad(append(slices.Clone(data), 0))
	a := slices.Clone(data)
	a[44] ^= 1
	bad(a)
	// Mutations with correct CRC must also fail the structural checks.
	mutate := func(data []byte, j int, v uint32) []byte {
		x := slices.Clone(data)
		binary.LittleEndian.PutUint32(x[j*4:], v)
		binary.LittleEndian.PutUint32(x[28:], checksum(x))
		return x
	}
	for _, v := range [][2]uint32{
		{0, 0}, {1, 0}, {2, math.MaxUint32}, {4, 5}, {5, 0}, {6, 4}, {6, 1},
		{8, 1}, {9, math.MaxInt32 + 1}, {10, 1}, {11, 5}, {12, 3}, {13, 2},
		{14, 0}, {17, 0}, {17, 1 << 31}, {17, 0x7f800000}, {21, 1},
	} {
		bad(mutate(data, int(v[0]), v[1]))
	}
	q, _, _ := Optimize([]float32{1, 1, 0, 1}, []float32{1, 0, 0, 1}, 2, 2, 2, Search{})
	if len(q.left.order) != 2 {
		t.Fatal("need a custom order for this check")
	}
	raw, _ := q.MarshalBinary()
	bad(mutate(raw, 10, 2))
	bad(mutate(raw, 11, 1))
	if _, err := new(Plan).MarshalBinary(); err != ErrEncoding {
		t.Fatal(err)
	}
}

func FuzzParse(f *testing.F) {
	p, _ := Prepare([]float32{1, 1, 2, 1}, []float32{1, 2, 2, 3}, 2, 2, 2, Options{})
	data, _ := p.MarshalBinary()
	f.Add(data)
	f.Add([]byte("FMR1"))
	f.Fuzz(func(t *testing.T, x []byte) {
		if len(x) > 1<<20 {
			return
		}
		if len(x) >= header {
			x = slices.Clone(x)
			binary.LittleEndian.PutUint32(x[28:], checksum(x))
		}
		if p, err := Parse(x); err == nil {
			y, err := p.MarshalBinary()
			if err != nil || !bytes.Equal(x, y) {
				t.Fatal("inconsistent encoding")
			}
		}
	})
}
