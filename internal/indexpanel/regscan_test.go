//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRegOffsets(t *testing.T) {
	g := rand.New(rand.NewPCG(70, 123))
	for step := 0; step <= 256; step++ {
		ids := make([]byte, 30)
		for j := range ids {
			ids[j] = byte(g.Uint32())
		}
		for j := 0; j < 10; j++ {
			ids[j] = 255
			ids[j+10] = 0
		}
		packed := make([]byte, 36)
		regEncodeTen(packed, ids, step)
		for i := range 3 {
			row := packed[12*i:]
			for j, x := range ids[10*i : 10*i+10] {
				addr := int(row[j/3])
				if j%3 != 0 {
					word := binary.LittleEndian.Uint32(row[4*(3-j%3):])
					addr = int(word >> (10 * (j / 3)) & 1023)
				}
				if 3*step*(j/3)+addr != step*j+int(x) {
					t.Fatal(step, i, j)
				}
			}
			if (row[11]>>7 != 0) != (i == 2) {
				t.Fatal("last bit", step, i)
			}
		}
	}
}

func TestRegEveryGroup(t *testing.T) {
	g := rand.New(rand.NewPCG(70, 2))
	for n := 1; n <= 16; n++ {
		k := n * 8
		m := 257 + n%4
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				x := i
				if i >= 256 {
					x = (j / 8) & 1
				}
				a[i*k+j] = int8((x >> (j & 7)) & 1)
			}
		}
		p, err := PackPeel(a, m, k, 0, false)
		if err != nil || p.Groups() != n {
			t.Fatal(n, err)
		}
		for _, size := range []int{0, 1, 2} {
			b := make([]int8, 4*k)
			for j := range b {
				b[j] = []int8{-128, 127, int8(g.Uint32())}[size]
			}
			want := make([]int32, m*4)
			for i, v := range a {
				if v != 0 {
					for j := range 4 {
						want[i/k*4+j] += int32(b[i%k*4+j])
					}
				}
			}
			before := slices.Clone(p.data)
			for mode := RegOriginal; mode <= RegWide; mode++ {
				plan, e := PackRegScan(p, mode)
				if e != nil {
					t.Fatal(e)
				}
				extra := 0
				if mode >= RegPad {
					extra = (n*m - p.Bytes()) & 3
				}
				if mode == RegWide && n == 10 {
					extra += 2 * m
				}
				if plan.Bytes() != p.Bytes()+extra || plan.WorkLen4() != p.WorkLen4() {
					t.Fatal(n, mode, "layout")
				}
				dst := make([]int32, 4*m+1)
				w := make([]uint32, plan.WorkLen4()+1)
				dst[4*m], w[len(w)-1] = 441, 41
				if err := plan.Mul4(dst[:4*m], b, w[:len(w)-1]); err != nil || !slices.Equal(want, dst[:4*m]) || dst[4*m] != 441 ||
					w[len(w)-1] != 41 || !slices.Equal(before, p.data) {
					t.Fatal(n, mode, size, err)
				}
				if plan.Mul4(dst[:4*m], b, w[:len(w)-2]) != ErrShape {
					t.Fatal("scratch")
				}
			}
		}
	}
}

func TestRegInvalid(t *testing.T) {
	if _, err := PackRegScan(nil, RegByte); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRegPrefix([]int8{2}, 1, 8, 0, RegByte); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRegPrefix(make([]int8, 128), 1, 128, 16, RegWide+1); err != ErrShape {
		t.Fatal(err)
	}
	p, err := PackRegPrefix(make([]int8, 128), 1, 128, 16, RegWord)
	if err != nil || p.Mul4(make([]int32, 4), make([]int8, 512), make([]uint32, p.WorkLen4())) != nil {
		t.Fatal(err)
	}
}
