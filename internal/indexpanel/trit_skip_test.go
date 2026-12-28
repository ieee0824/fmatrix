package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"hash"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTritSkipWire(t *testing.T) {
	var a [2 * 128]int8
	a[0], a[1], a[3], a[63], a[64], a[127] = 1, -1, 1, -1, 1, -1
	p, e := PackTritSkip(a[:], 2, 128)
	want := []byte{0xff, 0xde, 0xee, 0x09, 0x02, 0xf8, 0x01, 0xf8,
		0xff, 0xff, 0xff, 0}
	if e != nil || !bytes.Equal(p.data, want) || p.WorkLen4() != 1024 {
		t.Fatalf("full %+v %v", p, e)
	}
	p, e = PackTritSkip2(a[:], 2, 128)
	want = []byte{0xff, 0xde, 0x09, 0x02, 0xf8, 0, 0, 0,
		0xff, 0xff, 0, 0, 0xff, 0xee, 0x01, 0xf8, 0xff, 0xff, 0, 0}
	if e != nil || !bytes.Equal(p.data, want) || p.WorkLen4() != 512 {
		t.Fatalf("half %+v %v", p, e)
	}
}

func TestTritSkipLimits(t *testing.T) {
	// Create the requested count per sign and bank independently. Within
	// each four-column group column 0 is positive and column 1 negative.
	for _, q := range [][4]int{
		{}, {15}, {16}, {14, 0, 0, 15}, {15, 0, 0, 15}, {8, 6, 9, 6},
		{8, 7, 7, 7}, {0, 16}, {13, 0, 2, 14}, {16, 16, 16, 16},
	} {
		var a [128]int8
		for k, count := range q {
			for j := range count {
				a[64*(k/2)+4*j+k%2] = 1 - 2*int8(k%2)
			}
		}
		p, e := PackTritSkip(a[:], 1, 128)
		dense := slices.Max(q[:]) == 16 || q[0]+q[1]+q[2]+q[3] >= 30
		if e != nil || (p.data[0] != 255) != dense {
			t.Fatalf("full: %v %+v %v", q, p, e)
		}
		p, e = PackTritSkip2(a[:], 1, 128)
		if e != nil {
			t.Fatal(e)
		}
		at := 0
		for bank := range 2 {
			h := q[2*bank] + q[2*bank+1]
			if (p.data[at] == 255) != (h <= 14) {
				t.Fatalf("half: %v bank=%d %+v", q, bank, p)
			}
			at += min(16, (h+5)&^3)
		}
		if at != p.Bytes() {
			t.Fatalf("half: %v got %d want %d", q, p.Bytes(), at)
		}
	}
}

func TestTritSkipProduct(t *testing.T) {
	rng := rand.New(rand.NewSource(912801))
	for _, m := range []int{1, 2, 3, 15, 16, 17, 81, 257, 4096} {
		a := make([]int8, m*128)
		for i := range m {
			r := a[128*i : 128*i+128]
			switch {
			case i < 2:
				for j := range r {
					r[j] = int8(2*i - 1)
				}
			case i < 83:
				for j := range 32 {
					p := (i - 2 + 11*j) % 81
					for k := range 4 {
						r[4*j+k] = int8(p%3) - 1
						p /= 3
					}
				}
			default:
				for j := range r {
					if rng.Intn(128) < (i+13*(j/64))%64 {
						r[j] = int8(2*rng.Intn(2) - 1)
					}
				}
			}
		}
		input := slices.Clone(a)
		for _, pack := range []func([]int8, int, int) (*TritSkip, error){PackTritSkip, PackTritSkip2} {
			p, e := pack(a, m, 128)
			if e != nil || !slices.Equal(a, input) || p.Bytes() > 32*m ||
				p.Bytes() != p.BackingBytes() || p.Bytes()&3 != 0 {
				t.Fatalf("left m=%d %v", m, e)
			}
			stream := slices.Clone(p.data)
			for pass := range 2 {
				b := make([]int8, 512)
				for j := range b {
					b[j] = int8(rng.Intn(256) - 128)
					if pass == 0 && j%4 < 2 {
						b[j] = int8(-128 + 255*(j%4))
					}
				}
				orig := slices.Clone(b)
				const guard = 0x6d51c2bd
				out := make([]int32, 4*m+2)
				work := make([]uint32, p.WorkLen4()+2)
				out[0], out[len(out)-1] = guard, guard
				work[0], work[len(work)-1] = guard, guard
				if e := p.Mul4(out[1:len(out)-1], b, work[1:len(work)-1]); e != nil {
					t.Fatal(e)
				}
				if out[0] != guard || out[len(out)-1] != guard ||
					work[0] != guard || work[len(work)-1] != guard ||
					!slices.Equal(b, orig) || !bytes.Equal(stream, p.data) {
					t.Fatal("guard or input changed")
				}
				for i := range m {
					var want [4]int32
					for j, x := range a[128*i : 128*i+128] {
						for k := range 4 {
							want[k] += int32(x) * int32(b[4*j+k])
						}
					}
					if !slices.Equal(out[1+4*i:5+4*i], want[:]) {
						t.Fatalf("half=%t m=%d i=%d got %v want %v", p.half, m, i, out[1+4*i:5+4*i], want)
					}
				}
			}
		}
	}
}

func TestTritSkipReject(t *testing.T) {
	if (*TritSkip)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, pack := range []func([]int8, int, int) (*TritSkip, error){PackTritSkip, PackTritSkip2} {
		var a [128]int8
		for _, v := range []int8{-128, -2, 2, 127} {
			a[127] = v
			if _, e := pack(a[:], 1, 128); e != ErrShape {
				t.Fatalf("accepted %d", v)
			}
		}
		a[127] = 0
		for _, dims := range [][2]int{{0, 128}, {4097, 128}, {1, 127}, {2, 128}} {
			if _, e := pack(a[:], dims[0], dims[1]); e != ErrShape {
				t.Fatalf("accepted %v", dims)
			}
		}
		p, e := pack(a[:], 1, 128)
		if e != nil {
			t.Fatal(e)
		}
		b := make([]int8, 512)
		out := make([]int32, 4)
		w := make([]uint32, p.WorkLen4())
		if p.Mul4(out[:3], b, w) != ErrShape || p.Mul4(out, b[:511], w) != ErrShape ||
			p.Mul4(out, b, w[:len(w)-1]) != ErrShape {
			t.Fatal("accepted bad buffers")
		}
	}
}

// Set FMATRIX_SKIP_FIXTURES=1 to compare all 26 development panels.
// The two constants come from tools/trit_block_sparse.py, independently
// assigning masks and checking the decoded coefficients and products.
func TestTritSkipDevelopment(t *testing.T) {
	if os.Getenv("FMATRIX_SKIP_FIXTURES") != "1" {
		t.Skip("needs local book development frames")
	}
	f, err := os.Open("../../results/row-order/book/cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil || len(records) != 27 {
		t.Fatalf("book inputs: %v", err)
	}
	sums := [2]hash.Hash{sha256.New(), sha256.New()}
	for _, r := range records[1:] {
		name := r[0]
		m, err := strconv.Atoi(r[2])
		if err != nil || m < 1 || m > 4096 || filepath.Base(name) != name || !strings.HasPrefix(name, "book-") {
			t.Fatal("development shape or name")
		}
		data, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != r[13] {
			t.Fatalf("%s frame: %v", name, err)
		}
		left, right := make([]int8, m*128), make([]int8, 512)
		for i := range left {
			left[i] = int8(data[64+i])
		}
		for i := range right {
			right[i] = int8(data[64+len(left)+i])
		}
		answers := data[576+len(left):]
		for which, pack := range []func([]int8, int, int) (*TritSkip, error){PackTritSkip2, PackTritSkip} {
			p, e := pack(left, m, 128)
			if e != nil || p.Bytes() > 32*m || p.Bytes() != p.BackingBytes() {
				t.Fatalf("%s retained bytes: %v", name, e)
			}
			v := sha256.Sum256(p.data)
			sums[which].Write([]byte(name + "\x00"))
			sums[which].Write(v[:])
			dst := make([]int32, 4*m)
			if e = p.Mul4(dst, right, make([]uint32, p.WorkLen4())); e != nil {
				t.Fatal(e)
			}
			for i, x := range dst {
				if uint32(x) != binary.LittleEndian.Uint32(answers[4*i:]) {
					t.Fatalf("%s mode %d lane %d", name, which, i)
				}
			}
		}
	}
	for which, expected := range []string{"39b4ee1dcaaea03ce8a88a1db9711d9e38e0422c0edfe1ea34b24502d3542f4b", "f3c3b1c930ea828f8605c53f9a415886d83c24250648dec194e380a5222b352b"} {
		if fmt.Sprintf("%x", sums[which].Sum(nil)) != expected {
			t.Fatalf("mode %d digest %x", which, sums[which].Sum(nil))
		}
	}
}
