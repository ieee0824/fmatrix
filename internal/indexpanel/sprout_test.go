package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"unsafe"

	"fmatrix/internal/arbor"
)

func TestSproutMatrix(t *testing.T) {
	rng := rand.New(rand.NewPCG(138, 732))
	var chain arbor.Recipe
	chain[0] = 127
	chain[19] = 1
	for i := 1; i < 127; i++ {
		chain[18+2*i], chain[19+2*i] = byte(i+1), byte(127+i)
	}
	flip := chain
	for j := range 16 {
		flip[2+j] = byte(rng.Uint32())
	}
	for _, m := range []int{1, 2, 3, 7, 8, 15, 16, 31, 32, 33, 63, 64, 65, 129, 145} {
		pad := m & 3
		a := make([]int8, pad+128*m)[pad:]
		for i := range m {
			for j := range 128 {
				x := rng.IntN(2)
				switch m {
				case 1, 31:
					x = 0
				case 2, 33:
					x = 1
				case 129:
					x = 0
					if j < i {
						x = 1
					}
				}
				a[128*i+j] = int8(x)
			}
		}
		set, e := arbor.Design(a, m, 128)
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range []arbor.Recipe{{}, chain, flip, set[arbor.Center]} {
			before := r
			q, err := PackQuads(a, m, 128, QuadsJump, &r)
			if err != nil {
				t.Fatal(err)
			}
			h := len(q.data) - q.start - m
			for mode := SproutScalar; mode <= SproutSized; mode++ {
				hints := []int{h}
				if mode == SproutSized {
					hints = []int{-1, 0, h - 1, h, h + 1, 128 * m, 128*m + 1, int(^uint(0) >> 1)}
				}
				for _, hint := range hints {
					p, e := PackSprout(a, m, 128, mode, &r, hint)
					if e != nil || p.start != q.start || p.m != q.m || p.mode != q.mode || !bytes.Equal(p.data, q.data) || cap(p.data) != len(p.data) || r != before {
						t.Fatalf("m=%d pairs=%d mode=%d hint=%d want=%d err=%v", m, r.Count(), mode, hint, h, e)
					}
				}
			}
		}
	}
}

func TestSproutTranspose(t *testing.T) {
	var s sproutBlock
	if unsafe.Sizeof(s) != 5248 || unsafe.Offsetof(s.row) != 1152 || unsafe.Offsetof(s.cursor) != 1024 {
		t.Fatal("ARM offsets")
	}
	var a [4096]int8
	for i := 0; i < len(a); i++ {
		a[i] = 1
		var r arbor.Recipe
		if !s.sproutBuild(a[:], 32, SproutBlock, &r) {
			t.Fatal(i)
		}
		for j, v := range s.mask[:128] {
			var want uint32
			if j == i%128 {
				want = 1 << (i / 128)
			}
			if v != want {
				t.Fatal(i, j, v)
			}
		}
		a[i] = 0
	}
}

func TestSproutShape(t *testing.T) {
	var r arbor.Recipe
	a := make([]int8, 4096)
	for _, v := range []struct {
		m, k int
		mode SproutMode
		rec  *arbor.Recipe
	}{
		{0, 128, 0, &r}, {-1, 128, 0, &r}, {1, 128, 0, &r}, {33, 128, 0, &r}, {32, 127, 0, &r},
		{32, 128, 0, nil}, {32, 128, 0, &arbor.Recipe{128}}, {32, 128, 0, &arbor.Recipe{1, 0}}, {32, 128, 0, &arbor.Recipe{1, 1, 19: 1}}, {32, 128, SproutSized + 1, &r},
	} {
		if _, e := PackSprout(a, v.m, v.k, v.mode, v.rec, 0); e != ErrShape {
			t.Fatalf("%+v %v", v, e)
		}
	}
	for _, x := range []int8{2, 3, 64, 127, -128, -1} {
		for _, i := range []int{0, 3, 14, 15, 16, 127, 128, 255, 1023, 3491, 4095} {
			a[i] = x
			for mode := SproutScalar; mode <= SproutSized; mode++ {
				if _, e := PackSprout(a, 32, 128, mode, &r, 0); e != ErrShape {
					t.Fatal(mode, i, x, e)
				}
			}
			a[i] = 0
		}
	}
	var s sproutBlock
	for j := range 128 {
		s.mask[j] = ^uint32(0)
	}
	for _, capacity := range []int{0, 1, 127, 128, 129, 131, 257, 129*32 - 1, 129 * 32} {
		buf := bytes.Repeat([]byte{0x9d}, capacity+8)
		_, _, ok := s.sproutEmit(buf[4:4+capacity], 32, 128, SproutBlock)
		if ok != (capacity == 129*32) || !bytes.Equal(buf[:4], bytes.Repeat([]byte{0x9d}, 4)) ||
			!bytes.Equal(buf[len(buf)-4:], buf[:4]) {
			t.Fatal(capacity, ok)
		}
	}
}
