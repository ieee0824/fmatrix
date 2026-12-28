package tritone

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand"
	"slices"
	"testing"
)

func TestWire(t *testing.T) {
	for _, tc := range []struct {
		v   int8
		n   int
		row []byte
	}{
		{0, 16, []byte{28, 0}},
		{1, 4, []byte{126, 254, 62, 126, 190, 254}},
		{-1, 4, []byte{0, 128, 0, 64, 128, 192}},
	} {
		var a [128]int8
		for j := range a {
			a[j] = tc.v
		}
		p, e := Pack(a[:], 1)
		if e != nil || p.Signs() != (tc.v != 0) || !bytes.Equal(p.data, bytes.Repeat(tc.row, tc.n)) {
			t.Fatalf("%d %v %+v", tc.v, e, p)
		}
	}
	// Three trits in A and B, two in C. Each 16-bit code is independent.
	for i := range 6561 {
		var a [128]int8
		f := i
		for j := range 8 {
			a[j] = int8(f%3) - 1
			f /= 3
		}
		p, e := Pack(a[:], 1)
		if e != nil {
			t.Fatal(e)
		}
		for j := range 8 {
			var b [128]int8
			var out [1]int32
			var work [512]uint32
			b[j] = -128
			if e := p.Mul1(out[:], b[:], work[:]); e != nil || out[0] != -128*int32(a[j]) {
				t.Fatalf("8-trit word %d column %d: %v %v", i, j, out, e)
			}
		}
	}
}

func TestMul(t *testing.T) {
	rng := rand.New(rand.NewSource(198042))
	for _, m := range []int{1, 2, 3, 16, 31, 64, 65, 255, 256, 257, 4096} {
		for _, signs := range []bool{false, true} {
			a := make([]int8, m*128)
			for j := range a {
				if signs {
					a[j] = int8(2*rng.Intn(2) - 1)
				} else {
					a[j] = int8(rng.Intn(3)) - 1
				}
			}
			if !signs {
				a[len(a)-1] = 0
			}
			in := slices.Clone(a)
			p, e := Pack(a, m)
			size := 32 * m
			if signs {
				size = 24 * m
			}
			if e != nil || p.Bytes() != size || p.Bytes() != p.BackingBytes() || p.WorkLen1() != 512 ||
				p.Signs() != signs || !slices.Equal(a, in) {
				t.Fatalf("pack m=%d signs=%t err=%v", m, signs, e)
			}
			clear(a)
			stream := bytes.Clone(p.data)
			for off := range 4 {
				var raw [131]int8
				b := raw[off : off+128]
				for j := range b {
					b[j] = int8(rng.Intn(256) - 128)
					if off == 0 {
						b[j] = -128
					}
					if off == 1 {
						b[j] = 127
					}
				}
				before := raw
				const guard = 0x6341df85
				work := make([]uint32, 514)
				out := make([]int32, m+2)
				work[0], work[513], out[0], out[m+1] = guard, guard, guard, guard
				for j := range m {
					out[1+j] = guard
				}
				if e := p.Mul1(out[1:m+1], b, work[1:513]); e != nil {
					t.Fatal(e)
				}
				if work[0] != guard || work[513] != guard || out[0] != guard || out[m+1] != guard ||
					before != raw || !bytes.Equal(stream, p.data) {
					t.Fatal("guard or input overwritten")
				}
				for i := range m {
					var want int32
					for j, x := range in[128*i : 128*i+128] {
						want += int32(x) * int32(b[j])
					}
					if out[1+i] != want {
						t.Fatalf("m=%d signs=%t off=%d row=%d got %d want %d", m, signs, off, i, out[1+i], want)
					}
				}
			}
		}
	}
}

func TestReject(t *testing.T) {
	for _, x := range []int{0, -1, 2, 4097} {
		if _, e := Pack(make([]int8, 128), x); e != ErrShape {
			t.Fatalf("shape %d", x)
		}
	}
	for _, x := range []int8{-128, -2, 2, 127} {
		a := make([]int8, 128)
		a[127] = x
		if _, e := Pack(a, 1); e != ErrTrit {
			t.Fatalf("trit %d", x)
		}
	}
	p, e := Pack(make([]int8, 128), 1)
	if e != nil {
		t.Fatal(e)
	}
	dst, b, w := make([]int32, 1), make([]int8, 128), make([]uint32, 512)
	if (*Plan)(nil).Mul1(dst, b, w) != ErrShape || (&Plan{}).Mul1(dst, b, w) != ErrShape ||
		p.Mul1(nil, b, w) != ErrShape || p.Mul1(dst, b[:127], w) != ErrShape || p.Mul1(dst, b, w[:511]) != ErrShape {
		t.Fatal("invalid buffer")
	}
}

func TestOneDigest(t *testing.T) {
	// Mirror the deterministic cross-language examples in tools/trit_one.py.
	h := sha256.New()
	for _, m := range []int{1, 3, 17, 64, 257} {
		for _, signs := range []bool{false, true} {
			a := make([]int8, 128*m)
			for i := range m {
				for j := range 128 {
					x := (91*i + 37*j + 21*i*j + 7*(j%19)) % 251
					if signs {
						a[128*i+j] = int8(2*(x%2) - 1)
					} else {
						a[128*i+j] = int8(x%3) - 1
					}
				}
			}
			p, e := Pack(a, m)
			if e != nil {
				t.Fatal(e)
			}
			h.Write(p.data)
			for pass := range 3 {
				var b [128]int8
				var w [512]uint32
				for j := range b {
					b[j] = int8(37*j + 91*pass)
					if pass == 0 {
						b[j] = -128
					}
					if pass == 1 {
						b[j] = 127
					}
				}
				dst := make([]int32, m)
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
		}
	}
	const expected = "96036ae9acf3061a9e717a355fe8e81520a293caeace92edce037b95d9df8415"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != expected {
		t.Fatalf("compressed bytes, table or output mismatch: %s", got)
	}
}
