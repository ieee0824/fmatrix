package tritdenseone

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"testing"
)

func check(t *testing.T, a []int8, m int) *Plan {
	t.Helper()
	input := slices.Clone(a)
	p, err := Pack(a, m)
	if err != nil || p.Bytes() != 128*m || p.BackingBytes() != p.Bytes() || p.WorkLen1() != 64 ||
		!slices.Equal(a, input) {
		t.Fatalf("pack m=%d: %v", m, err)
	}
	for i := range m {
		for j := range 128 {
			at := i*128 + j
			if i < m&^3 {
				at = (i/4)*512 + (j/4)*16 + 4*(i%4) + j%4
			}
			if p.data[at] != input[i*128+j] {
				t.Fatal("tile layout", i, j)
			}
		}
	}
	q, r := m/4, m%4
	rhs, scan := p.Cost()
	want := 6 + 583*q + 165*r
	if q > 0 {
		want += 7
	}
	if rhs != 86 || scan != want {
		t.Fatal("cost", m, rhs, scan)
	}
	clear(a)
	packed := slices.Clone(p.data)
	for offset := range 4 {
		var raw [131]int8
		b := raw[offset : offset+128]
		for j := range b {
			b[j] = int8(61*j + 17*offset - 128)
		}
		before := raw
		const guard = 0x7a6b3e29
		var w [66]uint32
		out := make([]int32, m+2)
		for i := range out {
			out[i] = guard
		}
		for i := range w {
			w[i] = guard
		}
		if e := p.Mul1(out[1:m+1], b, w[1:65]); e != nil {
			t.Fatal(e)
		}
		if out[0] != guard || out[m+1] != guard || w[0] != guard || w[65] != guard || raw != before ||
			!slices.Equal(p.data, packed) {
			t.Fatal("overrun or input mutation")
		}
		for j := range 128 {
			word := w[1+2*(j/4)+j%2]
			if int16(word>>(16*((j/2)%2))) != int16(b[j]) {
				t.Fatal("lane", j)
			}
		}
		for i := range m {
			var sum int32
			for j, x := range b {
				sum += int32(input[128*i+j]) * int32(x)
			}
			if sum != out[i+1] {
				t.Fatalf("offset %d m=%d row %d got %d want %d", offset, m, i, out[i+1], sum)
			}
		}
	}
	return p
}

func TestLayoutAndTails(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 63, 64, 65, 255, 256, 257, 509, 4096, 4097} {
		offset := m % 4
		a := make([]int8, 128*m+offset)[offset:]
		for i := range m {
			for j := range 128 {
				a[i*128+j] = int8(89*i + 31*j + 13*i*j + 7*(j%17))
			}
		}
		check(t, a, m)
	}
}

func TestAllSignedPairs(t *testing.T) {
	const m = 256
	var a [128 * m]int8
	for i := range a {
		a[i] = int8(i/128 - 128)
	}
	p, err := Pack(a[:], m)
	if err != nil {
		t.Fatal(err)
	}
	var b [128]int8
	var dst [m]int32
	var w [64]uint32
	for v := -128; v <= 127; v++ {
		for j := range b {
			b[j] = int8(v)
		}
		if e := p.Mul1(dst[:], b[:], w[:]); e != nil {
			t.Fatal(e)
		}
		for i, x := range dst {
			if want := int32((i - 128) * v * 128); x != want {
				t.Fatalf("a=%d b=%d got %d want %d", i-128, v, x, want)
			}
		}
	}
}

func TestUnitColumns(t *testing.T) {
	const m = 7
	var a [128 * m]int8
	for i := range a {
		a[i] = int8(37*i + 23*(i/128))
	}
	p, err := Pack(a[:], m)
	if err != nil {
		t.Fatal(err)
	}
	var b [128]int8
	var dst [m]int32
	var w [64]uint32
	for j := range b {
		b[j] = 1
		if err := p.Mul1(dst[:], b[:], w[:]); err != nil {
			t.Fatal(err)
		}
		for i, x := range dst {
			if x != int32(a[128*i+j]) {
				t.Fatal("row, column", i, j)
			}
		}
		b[j] = 0
	}
}

func TestShape(t *testing.T) {
	var a [129]int8
	for _, m := range []int{-1, 0, 2, math.MaxInt/128 + 1, math.MaxInt} {
		if _, err := Pack(a[:128], m); err != ErrShape {
			t.Fatalf("m=%d", m)
		}
	}
	for _, n := range []int{0, 1, 127, 129} {
		if _, err := Pack(a[:n], 1); err != ErrShape {
			t.Fatal("left length", n)
		}
	}
	p, err := Pack(a[:128], 1)
	if err != nil {
		t.Fatal(err)
	}
	var dst [2]int32
	var w [65]uint32
	if p.Mul1(dst[:], a[:128], w[:]) != ErrShape || p.Mul1(dst[:1], a[:], w[:]) != ErrShape ||
		p.Mul1(dst[:1], a[:127], w[:]) != ErrShape || p.Mul1(dst[:1], a[:128], w[:63]) != ErrShape ||
		(*Plan)(nil).Mul1(dst[:1], a[:128], w[:]) != ErrShape ||
		(&Plan{}).Mul1(nil, a[:128], w[:]) != ErrShape ||
		p.Mul1(dst[:1], a[:128], w[:]) != nil {
		t.Fatal("invalid buffer checks")
	}
}

func TestDigest(t *testing.T) {
	h := sha256.New()
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 509} {
		a := make([]int8, 128*m)
		for i := range a {
			a[i] = int8(37*i + 19*(i/128) + 13*(i%5))
		}
		p, e := Pack(a, m)
		if e != nil {
			t.Fatal(e)
		}
		bits := make([]byte, len(a))
		for i, x := range p.data {
			bits[i] = byte(x)
		}
		h.Write(bits)
		var b [128]int8
		for i := range b {
			b[i] = int8(119*i + 61)
		}
		dst := make([]int32, m)
		var w [64]uint32
		if e := p.Mul1(dst, b[:], w[:]); e != nil {
			t.Fatal(e)
		}
		for _, x := range w {
			h.Write(binary.LittleEndian.AppendUint32(nil, x))
		}
		for _, x := range dst {
			h.Write(binary.LittleEndian.AppendUint32(nil, uint32(x)))
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "b24bc24a2e9af5686e5b9a2bf1f6b749f336ca0db358e8c2e4255ff0bda27b6b" {
		t.Fatalf("independent layout/product digest: %s", got)
	}
}
