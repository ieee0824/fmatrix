package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"fmatrix/internal/arbor"
)

func checkQuadStream(t *testing.T, p *Quads, raw []byte, prefix int) {
	t.Helper()
	unit := 4
	if p.mode == QuadsPair {
		unit = 2
	}
	pad := p.start - prefix
	if p.start%unit != 0 || pad < 0 || pad >= unit || p.Bytes() != len(raw)+pad ||
		!bytes.Equal(p.data[:prefix], raw[:prefix]) || !bytes.Equal(p.data[prefix:p.start], make([]byte, pad)) {
		t.Fatal("wrong header or padding")
	}
	head, tail := p.start, len(p.data)
	for i := range p.m {
		tail--
		n := int(raw[prefix])
		if int(p.data[tail]) != n || n > 128 {
			t.Fatal("count", i)
		}
		prefix++
		for j, want := range raw[prefix : prefix+n] {
			var got byte
			if j < n-n%unit {
				got = p.data[head]
				head++
			} else {
				tail--
				got = p.data[tail]
			}
			if got != want {
				t.Fatal("wrong term", i, j)
			}
		}
		prefix += n
	}
	if head != tail || prefix != len(raw) {
		t.Fatal("leftover bytes")
	}
}

func TestQuads(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 44))
	var longest arbor.Recipe
	longest[0] = 127
	for i := range 127 {
		if i == 0 {
			longest[18], longest[19] = 0, 1
		} else {
			longest[18+2*i], longest[19+2*i] = byte(i+1), byte(127+i)
		}
	}
	for _, m := range []int{1, 31, 32, 33, 129, 257} {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range 128 {
				if m == 129 {
					if j < i {
						a[i*128+j] = 1
					}
				} else {
					a[i*128+j] = int8(rng.IntN(2))
				}
			}
		}
		rec, e := arbor.Design(a, m, 128)
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range []arbor.Recipe{{}, longest, rec[arbor.Center]} {
			before := r
			center, e := PackArbor(a, m, 128, ArborCenter, &r)
			if e != nil {
				t.Fatal(e)
			}
			tiles, e := PackTiles(a, m, 128, TileChoose)
			if e != nil {
				t.Fatal(e)
			}
			var plain []byte
			for mode := QuadsPair; mode <= QuadsTileJump; mode++ {
				p, e := PackQuads(a, m, 128, mode, &r)
				if e != nil {
					t.Fatal(e)
				}
				if mode == QuadsTileJump {
					checkQuadStream(t, p, tiles.data, tileHeader)
				} else {
					checkQuadStream(t, p, center.data, 17+2*r.Count())
					if mode == QuadsPlain {
						plain = p.data
					}
					if mode > QuadsPlain && !bytes.Equal(plain, p.data) {
						t.Fatal("scan changed input")
					}
				}
				if p.WorkLen4() > 512 {
					t.Fatal("table exceeds budget")
				}
				if before != r {
					t.Fatal("recipe changed")
				}
				clear(r[:])
				snapshot := bytes.Clone(p.data)
				for trial := range 3 {
					b := make([]int8, 513)[trial&1:][:512]
					for j := range b {
						b[j] = []int8{-128, 127, int8(rng.Uint32())}[trial]
					}
					check(t, p, b, reference(a, b, m, 128))
				}
				if !bytes.Equal(snapshot, p.data) {
					t.Fatal("not reusable")
				}
				r = before
			}
		}
	}
}

func TestQuadErrors(t *testing.T) {
	a := make([]int8, 128)
	var r arbor.Recipe
	for _, tc := range []struct {
		m, k int
		mode QuadsMode
		rec  *arbor.Recipe
	}{
		{0, 128, QuadsPlain, &r}, {2, 64, QuadsJump, &r}, {2, 128, QuadsPair, &r},
		{1, 128, QuadsJump, nil}, {1, 128, QuadsTileJump + 1, &r},
	} {
		if _, e := PackQuads(a, tc.m, tc.k, tc.mode, tc.rec); e != ErrShape {
			t.Fatal("invalid arguments")
		}
	}
	for _, mode := range []QuadsMode{QuadsJump, QuadsTileJump} {
		for j := range a {
			a[j] = -1
			if _, e := PackQuads(a, 1, 128, mode, &r); e != ErrShape {
				t.Fatal("non-binary")
			}
			a[j] = 0
		}
	}
	var p *Quads
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
