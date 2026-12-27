//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/coindex"
)

func TestTrioCollisions(t *testing.T) {
	// Exercise a single 256-long cluster, the last slot, rank 255,
	// duplicates and a further distinct 24-bit key.
	var rows []byte
	for x := uint32(0); len(rows) < 257*3; x++ {
		if x*0x9e3779b1>>23 == 511 {
			rows = append(rows, byte(x), byte(x>>8), byte(x>>16))
		}
	}
	g := coindex.Part{ID: [3]uint8{0, 1, 2}, Size: 3}
	var set trioSet
	tags := make([]byte, 512)
	data := append(slices.Clone(rows[:768]), rows[:768]...)
	if set.scan(data, 3, g, tags, 0, 1) != 256 {
		t.Fatal("merged keys")
	}
	for i, v := range tags {
		if v != byte(i) {
			t.Fatal(i, v)
		}
	}
	if set.scan(rows, 3, g, nil, 0, 0) != 257 {
		t.Fatal("missed overflow")
	}
}

func checkTrio(t *testing.T, p *TrioPlan, a []int8) {
	t.Helper()
	m, k := p.m, p.k
	left := slices.Clone(p.data)
	dst := make([]int32, 4*m+2)
	dst[0], dst[len(dst)-1] = 23, -15
	w := make([]uint32, p.WorkLen4()+2)
	b := make([]int8, 4*k)
	for round := range 3 {
		for i := range b {
			b[i] = []int8{-128, 127, int8(i*73 + i/5)}[round]
		}
		saved := slices.Clone(b)
		for i := range w {
			w[i] = 0x73576011
		}
		y, work := dst[1:len(dst)-1], w[1:len(w)-1]
		if p.Mul4(y, b, work) != nil {
			t.Fatal("multiply")
		}
		for i := range m {
			for d := range 4 {
				var x int32
				for j, v := range a[i*k : i*k+k] {
					x += int32(v) * int32(b[4*j+d])
				}
				if x != y[4*i+d] {
					t.Fatal("value", i, d, x, y[4*i+d])
				}
			}
		}
		if dst[0] != 23 || dst[len(dst)-1] != -15 || w[0] != 0x73576011 || w[len(w)-1] != 0x73576011 ||
			!slices.Equal(left, p.data) || !slices.Equal(b, saved) {
			t.Fatal("overwrite")
		}
		if p.Mul4(y[:len(y)-1], b, work) != ErrShape || p.Mul4(y, b[1:], work) != ErrShape ||
			p.Mul4(y, b, work[1:]) != ErrShape {
			t.Fatal("shape")
		}
		if testing.AllocsPerRun(2, func() { p.Mul4(y, b, work) }) != 0 {
			t.Fatal("allocation")
		}
	}
}

func TestTrioWidths(t *testing.T) {
	r := rand.New(rand.NewPCG(261228, 17))
	for n := 1; n <= 16; n++ {
		for _, m := range []int{1, 31, 257, 769} {
			k := 8 * n
			a := make([]int8, m*k)
			for i := range m {
				for g := range n {
					x := r.IntN(256)
					if g%3 == 0 {
						x = (13*i + g) % 11
					}
					if g%3 == 2 {
						x = (i*3 + g) % 13
					}
					for j := range 8 {
						a[k*i+8*g+j] = int8(x >> j & 1)
					}
				}
			}
			for mode := TrioFast4; mode <= TrioSafe; mode++ {
				p, err := PackTrios(a, m, k, mode)
				if err != nil {
					t.Fatal(n, m, mode, err)
				}
				if mode >= TrioSolo && (p.Groups() > n || p.Groups()*trioLimit(mode) < n) {
					t.Fatal("cover")
				}
				checkTrio(t, p, a)
			}
		}
	}
}

func TestBadTrios(t *testing.T) {
	for _, k := range []int{-1, 0, 1, 17, 127, 129, 136} {
		if _, err := PackTrios(make([]int8, max(0, k)), 1, k, TrioThird); err != ErrShape {
			t.Fatal(k)
		}
	}
	a := make([]int8, 128)
	if _, err := PackTrios(a, 1, 128, TrioSafe+1); err != ErrShape {
		t.Fatal("mode")
	}
	a[5] = 2
	if _, err := PackTrios(a, 1, 128, TrioSolo); err != ErrShape {
		t.Fatal("non-binary")
	}
	if (*TrioPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
