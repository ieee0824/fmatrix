//go:build !armprobe || (digit3probe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"strconv"
	"testing"
)

func testTritDigits(t *testing.T, a, b []int8) [4][32]byte {
	t.Helper()
	m := len(a) / 128
	expected := make([]int32, 4*m)
	for j, x := range a {
		for k := range 4 {
			expected[4*(j/128)+k] += int32(x) * int32(b[4*(j%128)+k])
		}
	}
	var hashes [4][32]byte
	for id, s := range tritDigitLayouts {
		p, e := PackTritDigits(a, m, 128, s.small, s.delta)
		if e != nil || p.Bytes() != s.stride*m || p.BackingBytes() != p.Bytes() || p.WorkLen4() != s.words {
			t.Fatalf("shape %d %d", id, m)
		}
		hashes[id] = sha256.Sum256(p.data)
		old := bytes.Clone(p.data)
		const poison = 0x6729cb5a
		w := make([]uint32, p.WorkLen4()+3)
		dst := make([]int32, 4*m+3)
		for j := range w {
			w[j] = poison
		}
		for j := range dst {
			dst[j] = poison
		}
		if e = p.Mul4(dst[1:1+4*m], b, w[1:1+p.WorkLen4()]); e != nil {
			t.Fatal(e)
		}
		for j, v := range expected {
			if got := dst[j+1]; got != v {
				t.Fatalf("layout %d m=%d output %d got %d want %d", id, m, j, got, v)
			}
		}
		if !bytes.Equal(old, p.data) || w[0] != poison || w[1+p.WorkLen4()] != poison ||
			dst[0] != poison || dst[1+4*m] != poison {
			t.Fatal("sentinel or packed data changed")
		}
		if p.Mul4(dst[1:4*m], b, w) != ErrShape ||
			p.Mul4(dst[1:1+4*m], b[:511], w) != ErrShape ||
			p.Mul4(dst[1:1+4*m], b, w[:p.WorkLen4()-1]) != ErrShape {
			t.Fatal("invalid product")
		}
	}
	return hashes
}

func TestTritDigits(t *testing.T) {
	b := make([]int8, 512)
	for j := range b {
		b[j] = int8(91*j - 128)
		if j%4 == 0 {
			b[j] = -128
		}
		if j%4 == 1 {
			b[j] = 127
		}
	}
	for _, m := range [...]int{1, 2, 3, 9, 27, 65, 729, 4096} {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range 128 {
				u := i
				for k := 0; k < j%6; k++ {
					u /= 3
				}
				x := int8(u%3) - 1
				if i < 3 && m != 729 {
					x = [3]int8{-1, 1, 0}[i]
				}
				a[i*128+j] = x
			}
		}
		testTritDigits(t, a, b)
	}
}

func TestTritDigitsReject(t *testing.T) {
	a := make([]int8, 128)
	for _, r := range []struct{ m, k, n int }{{0, 128, 0}, {1, 127, 128}, {4097, 128, 0}, {1, 128, 127}} {
		if _, e := PackTritDigits(a[:r.n], r.m, r.k, true, true); e != ErrShape {
			t.Fatal(r)
		}
	}
	for j := range a {
		for _, x := range [...]int8{-128, -2, 2, 127} {
			a[j] = x
			if _, e := PackTritDigits(a, 1, 128, true, true); e != ErrShape {
				t.Fatal(j, x)
			}
		}
		a[j] = 0
	}
	var empty *TritDigits
	if empty.Mul4(nil, nil, nil) != ErrShape || new(TritDigits).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

// Optional audit from tools/trit_block_codec.py --go. Input contains the
// original operands and digests of the four independently packed layouts.
func TestTritDigitsAudit(t *testing.T) {
	value := os.Getenv("FMATRIX_DIGITS")
	if value == "" {
		t.Skip("optional host audit")
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 128 {
		t.Fatal(value)
	}
	read := func(v any) {
		t.Helper()
		if e := binary.Read(os.Stdin, binary.LittleEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	for i := range n {
		var m uint32
		read(&m)
		if m < 1 || m > 4096 {
			t.Fatal("m")
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		var want [4][32]byte
		read(a)
		read(b)
		read(&want)
		got := testTritDigits(t, a, b)
		if got != want {
			t.Fatal("wire mismatch", i)
		}
	}
	if got, e := os.Stdin.Read(make([]byte, 1)); got != 0 || e != io.EOF {
		t.Fatal("trailing records")
	}
}
