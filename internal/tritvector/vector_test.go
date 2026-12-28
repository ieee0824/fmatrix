package tritvector

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
)

func sample(m int) ([]int8, []int8) {
	a := make([]int8, 128*m)
	b := make([]int8, 512)
	seed := uint32(0x7c6431eb)
	for pos := range a {
		seed = 1664525*seed + 1013904223
		a[pos] = int8((seed>>8)%3) - 1
		if i := pos / 128; i < 3 {
			a[pos] = int8(i) - 1
		}
	}
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(37*j+19), int8(128-47*j)
	}
	return a, b
}

func reference(a, b []int8) []int32 {
	dst := make([]int32, len(a)/32)
	for i := range len(a) / 128 {
		for j := range 128 {
			for k := range 4 {
				dst[4*i+k] += int32(a[128*i+j]) * int32(b[4*j+k])
			}
		}
	}
	return dst
}

func check(t *testing.T, got, want []int32) {
	t.Helper()
	for i, x := range got {
		if x != want[i] {
			t.Fatalf("row %d col %d got %d want %d", i/4, i%4, x, want[i])
		}
	}
}

func TestProducts(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 29, 37, 255, 4095, 4096} {
		a, b := sample(m)
		raw := make([]byte, 32*m)
		if !packGo(raw, a, m) {
			t.Fatal(m)
		}
		for _, table := range []int{2048, 4096} {
			p, err := Pack(a, m, table)
			if err != nil || p.Bytes() != 32*m || p.BackingBytes() != 32*m || p.WorkLen4() != 0 || !slices.Equal(raw, p.data) {
				t.Fatalf("pack %d table %d: %v", m, table, err)
			}
			storage := make([]int32, 4*m+2)
			storage[0], storage[len(storage)-1] = 1<<30, -1<<30
			dst := storage[1 : len(storage)-1]
			orig := slices.Clone(b)
			for step := range 2 {
				want := reference(a, b)
				if err := p.Mul4(dst, b, nil); err != nil {
					t.Fatal(err)
				}
				check(t, dst, want)
				mulGo(dst, p.data, b, m)
				check(t, dst, want)
				if !slices.Equal(p.data, raw) || storage[0] != 1<<30 || storage[len(storage)-1] != -1<<30 {
					t.Fatal("left or output guard")
				}
				if step == 0 && !slices.Equal(orig, b) {
					t.Fatal("b changed")
				}
				slices.Reverse(b)
			}
		}
	}
}

func TestReject(t *testing.T) {
	a, b := sample(3)
	for _, n := range []int{0, -1, 1, 4097, 1 << 30} {
		if _, err := Pack(a, n, 2048); err != ErrShape {
			t.Fatal(n, err)
		}
	}
	for _, limit := range []int{0, 1024, 2047, 4097} {
		if _, err := Pack(a, 3, limit); err != ErrShape {
			t.Fatal(limit, err)
		}
	}
	for pos := range a {
		old := a[pos]
		for _, x := range []int8{-128, -2, 2, 127} {
			a[pos] = x
			if _, err := Pack(a, 3, 2048); err != ErrTrit {
				t.Fatal(pos, x, err)
			}
		}
		a[pos] = old
	}
	p, err := Pack(a, 3, 2048)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]int32, 12)
	if p.Mul4(dst[:11], b, nil) != ErrShape || p.Mul4(dst, b[:511], nil) != ErrShape || (*Plan)(nil).Mul4(dst, b, nil) != ErrShape || (&Plan{}).Mul4(nil, b, nil) != ErrShape {
		t.Fatal("invalid buffer")
	}
}

func TestNoAllocation(t *testing.T) {
	a, b := sample(19)
	p, e := Pack(a, 19, 2048)
	if e != nil {
		t.Fatal(e)
	}
	dst := make([]int32, 4*19)
	if n := testing.AllocsPerRun(4, func() {
		if p.Mul4(dst, b, nil) != nil {
			t.Fatal("mul")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}

// Python generates byte order and expected products independently in
// tools/trit_vector.py. Hash both on every architecture, including purego.
func TestVectorDigest(t *testing.T) {
	h := sha256.New()
	for _, m := range []int{1, 2, 3, 4, 7, 8, 9, 13, 16, 17, 31, 33, 257} {
		a, b := sample(m)
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(p.data)
		dst := make([]int32, 4*m)
		if err := p.Mul4(dst, b, nil); err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(h, binary.LittleEndian, dst); err != nil {
			t.Fatal(err)
		}
	}
	const want = "53b782a5fe79d46aa25bdd8f5f9b3bb599f9e88addc106acacbf2bb240014bce"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Fatal(got)
	}
}
