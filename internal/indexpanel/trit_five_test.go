//go:build !armprobe || (fiveprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"slices"
	"strconv"
	"testing"
)

func checkTritFive(t *testing.T, a, b []int8) [2][32]byte {
	t.Helper()
	m := len(a) / 128
	expected := make([]int32, 4*m)
	for j, x := range a {
		for k := range 4 {
			expected[4*(j/128)+k] += int32(x) * int32(b[4*(j%128)+k])
		}
	}
	oldA, oldB := slices.Clone(a), slices.Clone(b)
	var hashes [2][32]byte
	for i, small := range []bool{true, false} {
		p, e := PackTritFive(a, m, 128, small)
		if e != nil || p.Bytes() != 26*m || p.BackingBytes() != 26*m || p.WorkLen4() != 486*(i+1) {
			t.Fatalf("shape m=%d small=%v error=%v", m, small, e)
		}
		hashes[i] = sha256.Sum256(p.data)
		before := bytes.Clone(p.data)
		const poison = 0x76409312
		w := make([]uint32, p.WorkLen4()+3)
		dst := make([]int32, 4*m+3)
		for off := 1; off <= 2; off++ {
			for j := range w {
				w[j] = poison
			}
			for j := range dst {
				dst[j] = poison
			}
			got := dst[off : off+4*m]
			if e = p.Mul4(got, b, w[off:off+p.WorkLen4()]); e != nil {
				t.Fatal(e)
			}
			for j, v := range expected {
				if got[j] != v {
					t.Fatalf("m=%d small=%v lane=%d got=%d want=%d", m, small, j, got[j], v)
				}
			}
			for j, v := range dst {
				if (j < off || j >= off+4*m) && v != poison {
					t.Fatalf("output guard %d", j)
				}
			}
			for j, v := range w {
				if (j < off || j >= off+p.WorkLen4()) && v != poison {
					t.Fatalf("work guard %d", j)
				}
			}
			if !bytes.Equal(p.data, before) || !slices.Equal(a, oldA) || !slices.Equal(b, oldB) {
				t.Fatal("input changed")
			}
		}
		if p.Mul4(dst[:4*m-1], b, w) != ErrShape || p.Mul4(dst[:4*m+1], b, w) != ErrShape ||
			p.Mul4(dst[:4*m], b[:511], w) != ErrShape || p.Mul4(dst[:4*m], b, w[:p.WorkLen4()-1]) != ErrShape {
			t.Fatal("invalid product")
		}
	}
	return hashes
}

func TestTritFive(t *testing.T) {
	b := make([]int8, 512)
	for j := range b {
		b[j] = int8(53*j - 128)
		if j%4 == 0 {
			b[j] = -128
		}
		if j%4 == 1 {
			b[j] = 127
		}
	}
	for _, m := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 243, 247, 4096} {
		a := make([]int8, 128*m)
		for i := range m {
			for group := range 26 {
				v := (i + 83*group) % 243
				for j := range min(5, 128-5*group) {
					x := int8(v%3) - 1
					v /= 3
					if i < 3 && m != 243 {
						x = [3]int8{-1, 1, 0}[i]
					}
					a[128*i+5*group+j] = x
				}
			}
		}
		checkTritFive(t, a, b)
	}
}

func TestTritFiveReject(t *testing.T) {
	a := make([]int8, 128)
	for _, small := range []bool{true, false} {
		for _, r := range []struct{ m, k, n int }{{0, 128, 0}, {-1, 128, 0}, {1, 127, 128}, {4097, 128, 0}, {1, 128, 127}} {
			if _, e := PackTritFive(a[:r.n], r.m, r.k, small); e != ErrShape {
				t.Fatal(r)
			}
		}
		for j := range a {
			for _, x := range [...]int8{-128, -2, 2, 127} {
				a[j] = x
				if _, e := PackTritFive(a, 1, 128, small); e != ErrShape {
					t.Fatal(j, x)
				}
			}
			a[j] = 0
		}
	}
	var p *TritFive
	if p.Mul4(nil, nil, nil) != ErrShape || new(TritFive).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

// TestTritFiveAudit receives the independent packer's digests on stdin.
// No panel files are read by the Go test.
func TestTritFiveAudit(t *testing.T) {
	v := os.Getenv("FMATRIX_FIVE")
	if v == "" {
		t.Skip("optional Python wire audit")
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 128 {
		t.Fatal("invalid record count")
	}
	read := func(x any) {
		t.Helper()
		if err := binary.Read(os.Stdin, binary.LittleEndian, x); err != nil {
			t.Fatal(err)
		}
	}
	for i := range n {
		var m uint32
		read(&m)
		if m < 1 || m > 4096 {
			t.Fatal("m")
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		read(a)
		read(b)
		var want [2][32]byte
		read(&want)
		if got := checkTritFive(t, a, b); got != want {
			t.Fatalf("wire mismatch for record %d", i)
		}
	}
	if n, e := os.Stdin.Read(make([]byte, 1)); n != 0 || e != io.EOF {
		t.Fatal("trailing input")
	}
}
