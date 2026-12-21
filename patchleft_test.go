package fmatrix

import (
	"bytes"
	"fmatrix/internal/fixture"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
)

func TestPreparedPatch(t *testing.T) {
	const m, k = 131, 1088
	rng := rand.New(rand.NewPCG(2011, uint64(m*k+21)))
	a, _ := fixture.Diagonal(m, k, 1, rng)
	for _, bits := range []int{8, 16} {
		raw := slices.Clone(a)
		d := Patch(raw, m, k, 64)
		p, ok := d.PackPatchLeft(bits)
		if !ok || p.ReferenceBits() != bits || p.Bytes() != cap(p.data) {
			t.Fatal("left", bits)
		}
		prepare := d.AppendPiPatch8
		if bits == 16 {
			prepare = d.AppendPiPatch16
		}
		var products []*PatchProduct
		var rights, wants [][]float32
		for _, n := range []int{1, 4, 8, 17, 33, 73} {
			_, b := fixture.Diagonal(1, k, n, rng)
			b[len(b)-1] = math.Float32frombits(0x80000000)
			q, ok := p.PackRight(b, n)
			if !ok || q.left != p || q.RightBytes() != cap(q.right) {
				t.Fatal("unexpected retained capacity")
			}
			cost, ok := p.PiRightPanelBytes(b, n)
			if !ok || len(cost) != (n+7)/8 {
				t.Fatal("panels", n)
			}
			total := 0
			for _, v := range cost {
				total += v
			}
			if total != q.RightBytes() {
				t.Fatal("length", n)
			}
			for _, compact := range []bool{false, true} {
				probe := []byte{3, 2, 1}
				want, size, ok := prepare(probe, b, n, compact)
				got, valid := p.AppendPi(probe, b, n, compact)
				if !ok || !valid || size != p.Bytes() || !bytes.Equal(got, want) {
					t.Fatal(bits, n, compact, "wire")
				}
				if compact && (!bytes.Equal(got, q.AppendTo(probe)) || len(got) != 3+q.Bytes()) {
					t.Fatal("different compact operand")
				}
			}
			c := make([]float32, m*n)
			for i := range m {
				for j := range n {
					var sum int
					for u := range k {
						sum += int(a[i*k+u]) * int(b[u*n+j])
					}
					c[i*n+j] = float32(sum)
				}
			}
			products = append(products, q)
			rights = append(rights, slices.Clone(b))
			wants = append(wants, c)
			clear(b)
		}
		// Destroy every input backing array outside of the prepared objects.
		clear(raw)
		clear(d.codes)
		clear(d.offsets)
		for _, g := range d.groups {
			clear(g.rows)
		}
		equal := func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) }
		var wg sync.WaitGroup
		for j, q := range products {
			wg.Go(func() {
				x, y := make([]float32, m*k), make([]float32, k*q.n)
				q.Unpack(x, y)
				if !slices.EqualFunc(a, x, equal) || !slices.EqualFunc(y, rights[j], equal) {
					t.Error("unpack", bits, j)
				}
				c := make([]float32, m*q.n)
				var w DictionaryWorkspace
				w.MulPatchProduct(c, q)
				if !slices.Equal(c, wants[j]) {
					t.Error("both", bits, j)
				}
				w.MulPatchLeft(c, p, rights[j], q.n)
				if !slices.Equal(c, wants[j]) {
					t.Error("left", bits, j)
				}
			})
		}
		wg.Wait()
		q := products[3]
		x, y, c := make([]float32, m*k), make([]float32, k*q.n), make([]float32, m*q.n)
		var w DictionaryWorkspace
		if alloc := testing.AllocsPerRun(3, func() {
			q.Unpack(x, y)
			w.MulPatchLeft(c, p, y, q.n)
			w.MulPatchProduct(c, q)
		}); alloc != 0 {
			t.Fatal("allocations", bits, alloc)
		}
		if _, ok := p.PackRight(nil, 1); ok {
			t.Fatal("empty B")
		}
		if _, ok := p.PiRightPanelBytes(nil, 8193); ok {
			t.Fatal("oversized B")
		}
		if buf, ok := p.AppendPi([]byte{1}, nil, 0, true); ok || !bytes.Equal(buf, []byte{1}) {
			t.Fatal("invalid width")
		}
	}
	if _, ok := Patch(a, m, k, 64).PackPatchLeft(12); ok {
		t.Fatal("invalid reference width")
	}
}

// This finite, full-rank input yielded nine representatives in the
// first group during initial validation. Never force a byte by dropping
// the high bit of an index; retain an exact 16-bit fallback.
func TestPreparedExtraRepresentative(t *testing.T) {
	const m, k = 131, 1088
	a, b := fixture.Diagonal(m, k, 1, rand.New(rand.NewPCG(2031, 33)))
	d := Patch(a, m, k, 64)
	count := len(d.groups[0].rows) / d.groups[0].width
	if _, ok := d.PackPatchLeft(8); ok && count > 8 {
		t.Fatal("truncated reference")
	}
	left, ok := d.PackPatchLeft(16)
	if !ok {
		t.Fatal("missing wider encoding")
	}
	q, ok := left.PackRight(b, 1)
	if !ok {
		t.Fatal("wrong product size")
	}
	x, y := make([]float32, m*k), make([]float32, k)
	q.Unpack(x, y)
	if !slices.Equal(x, a) || !slices.Equal(y, b) {
		t.Fatal("changed input")
	}
}
