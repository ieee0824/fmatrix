package fmatrix

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// The transform is over 96 independent bits. Test both round trips
// on their entire basis and on unrestricted words, including all ones.
func TestSixBijection(t *testing.T) {
	check := func(a, b, c uint32) {
		t.Helper()
		z := unpackSix(a, b, c)
		for _, v := range z {
			if v&^sixMask != 0 {
				t.Fatal("bad lanes")
			}
		}
		x, y, w := packSix(z)
		if a != x || b != y || c != w {
			t.Fatalf("word mismatch %x %x %x", a, b, c)
		}
	}
	check(0, 0, 0)
	check(^uint32(0), ^uint32(0), ^uint32(0))
	for i := range 96 {
		var words [3]uint32
		words[i/32] = 1 << uint(i%32)
		check(words[0], words[1], words[2])
		var z [8]uint32
		z[i/12] = 1 << uint(i%6+16*((i/6)%2))
		if z != unpackSix(packSix(z)) {
			t.Fatal("code", i)
		}
	}
	rng := rand.New(rand.NewPCG(16291, 9384))
	for range 10000 {
		check(rng.Uint32(), rng.Uint32(), rng.Uint32())
	}
}

func TestSixFormats(t *testing.T) {
	rng := rand.New(rand.NewPCG(89, 798))
	for _, d := range []int{16, 32, 96, 320, 512, 4096} {
		const m = 7
		w, x := make([]float32, d*m), make([]float32, d)
		for i := range w {
			w[i] = rng.Float32() - .75
		}
		for i := range x {
			x[i] = rng.Float32() - .5
		}
		clear(w[:d])
		for _, fit := range []bool{false, true} {
			pack := func(format ProjectionLayout) *Projection {
				if fit {
					p, ok := PackProjectionL2(w, m, d, format, true)
					if !ok {
						t.Fatal(d, fit)
					}
					return p
				}
				p, ok := PackProjection(w, m, d, format)
				if !ok {
					t.Fatal(d)
				}
				return p
			}
			a, b := pack(Q6Linear), pack(Q6Rotate)
			for _, p := range []*Projection{a, b} {
				if p.Bytes() != m*(3*d/4+4) || p.Bits() != 6 {
					t.Fatal(p.Bytes())
				}
			}
			left, right := make([]float32, d), make([]float32, d)
			for i := range m {
				if !a.Row(left, i) || !b.Row(right, i) || !slices.Equal(left, right) {
					t.Fatal(d, i, fit)
				}
				for j := range d {
					pos := i*d + j
					packed := binary.LittleEndian.Uint16(a.data[pos*6/8:])
					want := int32(packed>>uint(6*pos%8)&63) - 32
					if b.q(i, j) != want || left[j] != float32(want)*b.scale(i*d) {
						t.Fatal(i, j, d, fit)
					}
				}
			}
			u, v := make([]float32, m), make([]float32, m)
			q := make([]int16, d)
			if d <= 512 {
				if !a.MulVec16(u, x, q) || !b.MulVec16(v, x, q) || !slices.Equal(u, v) {
					t.Fatal("16-bit product", d, fit)
				}
				s, _ := QuantizeActivation16(q, x)
				for i := range m {
					var sum int64
					for j := range d {
						sum += int64(q[j]) * int64(a.q(i, j))
					}
					want := float32(float32(float32(sum)*s) * b.scale(i*d))
					if math.IsInf(float64(v[i]), 0) || v[i] != want {
						t.Fatal(i, d)
					}
				}
				if f := testing.AllocsPerRun(5, func() { b.MulVec16(v, x, q); b.Row(right, 2) }); f != 0 {
					t.Fatal("allocations", f)
				}
			} else if b.MulVec16(v, x, q) {
				t.Fatal("unbounded activation product")
			}
			if !a.MulVec(u, x, make([]int8, d)) || !b.MulVec(v, x, make([]int8, d)) || !slices.Equal(u, v) {
				t.Fatal("8-bit product", d)
			}
		}
	}
}

func TestSixPairLayouts(t *testing.T) {
	const rows = 10
	rng := rand.New(rand.NewPCG(323, 9412))
	for _, depth := range []int{16, 48, 96, 320, 512} {
		w, x := make([]float32, rows*depth), make([]float32, depth)
		for i := range w {
			w[i] = rng.Float32() - .49
		}
		clear(w[:depth])
		for j := range x {
			x[j] = rng.Float32() - .7
		}
		for _, layout := range []ProjectionLayout{Q6Rotate, Q6Literal, Q6RotatePair, Q6LiteralPair} {
			for _, fit := range []bool{false, true} {
				pack := func(l ProjectionLayout) *Projection {
					if fit {
						p, ok := PackProjectionL2(w, rows, depth, l, true)
						if !ok {
							t.Fatal(l)
						}
						return p
					}
					p, ok := PackProjection(w, rows, depth, l)
					if !ok {
						t.Fatal(l)
					}
					return p
				}
				a, b := pack(Q6Linear), pack(layout)
				if a.Bytes() != b.Bytes() {
					t.Fatal(layout, depth)
				}
				for i := range rows {
					for j := range depth {
						if a.q(i, j) != b.q(i, j) {
							t.Fatal(layout, depth, i, j, a.q(i, j), b.q(i, j))
						}
					}
				}
				u, v, q := make([]float32, rows), make([]float32, rows), make([]int16, depth)
				if !a.MulVec16(u, x, q) || !b.MulVec16(v, x, q) || !slices.Equal(u, v) {
					t.Fatal(layout, depth)
				}
			}
		}
		for _, l := range []ProjectionLayout{Q6RotatePair, Q6LiteralPair} {
			if _, ok := PackProjection(w[:depth], 1, depth, l); ok {
				t.Fatal(l)
			}
		}
	}
}
