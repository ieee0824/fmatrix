package tritfew

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func check(t *testing.T, a []int8) *Plan {
	t.Helper()
	m := len(a) / 128
	input := slices.Clone(a)
	p, e := Pack(a, m)
	if e != nil || p.BackingBytes() != p.Bytes() || p.Bytes() < 2*m || p.Bytes() > 32*m ||
		!slices.Equal(a, input) {
		t.Fatalf("pack m=%d err=%v", m, e)
	}
	stream := bytes.Clone(p.data)
	var totals Stats
	size := 0
	for i := range m {
		r := a[128*i : 128*i+128]
		n, h := 0, 0
		for j, x := range r {
			if x != 0 {
				n++
			}
			if j%8 == 0 || j%8 == 3 || j%8 == 6 {
				if r[j] != 0 || r[j+1] != 0 || (j%8 != 6 && r[j+2] != 0) {
					h++
				}
			}
		}
		switch {
		case n <= 30:
			totals.Short++
			totals.ShortTerms += n
			size += 2 + n
		case h <= 28:
			totals.Partial++
			totals.PartialTerms += h
			size += 4 + h
		default:
			totals.Dense++
			size += 32
		}
	}
	right, scan := p.Cost()
	if totals != p.Stats() || size != p.Bytes() ||
		(m == totals.Short && (right != 0 || p.WorkLen1() != 0)) ||
		(m != totals.Short && (right != 870 || p.WorkLen1() != 512)) ||
		scan != 8+10*totals.Short+3*totals.ShortTerms+48*totals.Partial+
			3*totals.PartialTerms+183*totals.Dense {
		t.Fatalf("metadata: m=%d stats=%+v want=%+v price=%d/%d", m, p.Stats(), totals, right, scan)
	}
	for off := range 4 {
		var raw [131]int8
		b := raw[off : off+128]
		for j := range b {
			b[j] = int8(37*j + 119*off)
			if off == 0 {
				b[j] = -128
			}
			if off == 1 {
				b[j] = 127
			}
		}
		original := raw
		const guard = 0x73ca288e
		w := make([]uint32, p.WorkLen1()+2)
		dst := make([]int32, m+2)
		for j := range w {
			w[j] = guard
		}
		for j := range dst {
			dst[j] = guard
		}
		var work []uint32
		if p.WorkLen1() > 0 {
			work = w[1:513]
		}
		if e := p.Mul1(dst[1:m+1], b, work); e != nil {
			t.Fatal(e)
		}
		if w[0] != guard || w[len(w)-1] != guard || dst[0] != guard || dst[m+1] != guard ||
			raw != original || !bytes.Equal(p.data, stream) {
			t.Fatal("guard or input overwritten")
		}
		for i := range m {
			var v int32
			for j, x := range a[128*i : 128*i+128] {
				v += int32(x) * int32(b[j])
			}
			if v != dst[1+i] {
				t.Fatalf("m=%d offset=%d row=%d got %d want %d", m, off, i, dst[1+i], v)
			}
		}
	}
	return p
}

func TestShort(t *testing.T) {
	var a []int8
	for n := 0; n <= 30; n++ {
		for q := 0; q <= n; q++ {
			var r [128]int8
			for j := range n {
				v := int8(1)
				if j < q {
					v = -1
				}
				r[(j*37+127)&127] = v
			}
			a = append(a, r[:]...)
		}
	}
	p := check(t, a)
	if p.Stats().Short != 496 || p.WorkLen1() != 0 {
		t.Fatal("short counts")
	}
	var row [128]int8
	row[0], row[5], row[127] = 1, -1, 1
	p = check(t, row[:])
	if !bytes.Equal(p.data, []byte{127, 0, 84, 5, 247}) {
		t.Fatalf("short order %x", p.data)
	}
}

func TestBoundaries(t *testing.T) {
	for _, n := range []int{0, 1, 29, 30, 31, 32, 127, 128} {
		var a [128]int8
		for j := range n {
			a[j] = -1
		}
		check(t, a[:])
	}
	for _, h := range []int{11, 27, 28, 29, 32} {
		var a [128]int8
		for j := range h {
			k := 8*(j/2) + 3*(j&1)
			a[k], a[k+1], a[k+2] = 1, -1, 1
		}
		p := check(t, a[:])
		if p.Bytes() != min(32, 4+h) || (p.Stats().Partial == 1) != (h <= 28) {
			t.Fatalf("h=%d", h)
		}
	}
	var a [4 * 128]int8
	a[0] = -1
	for i := range 128 {
		a[128+i] = 1
		a[384+i] = -1
		if i < 31 {
			a[256+i] = 1
		}
	}
	p := check(t, a[:])
	for _, n := range []int{0, 2, 30, 31, 32, p.Bytes() - 1, p.Bytes(), p.Bytes() + 1} {
		w := bytes.Repeat([]byte{0x9b}, n+2)
		if put(w[1:n+1:n+1], a[:], 4, false) != (n == p.Bytes()) || w[0] != 0x9b || w[n+1] != 0x9b {
			t.Fatalf("output size %d", n)
		}
	}
}

func TestMixed(t *testing.T) {
	rng := rand.New(rand.NewSource(213199))
	for _, m := range []int{1, 3, 16, 128, 255, 256, 257, 4096} {
		a := make([]int8, m*128)
		for i := range m {
			n := rng.Intn(129)
			for _, j := range rng.Perm(128)[:n] {
				a[128*i+j] = int8(2*rng.Intn(2) - 1)
			}
		}
		check(t, a)
	}
}

func TestBadShape(t *testing.T) {
	for _, m := range []int{-1, 0, 2, 4097} {
		if _, e := Pack(make([]int8, 128), m); e != ErrShape {
			t.Fatalf("bad shape %d", m)
		}
	}
	for _, x := range []int8{-128, -2, 2, 127} {
		var a [256]int8
		a[255] = x
		if _, e := Pack(a[:], 2); e != ErrTrit {
			t.Fatalf("bad trit %d", x)
		}
	}
	a := make([]int8, 128)
	for j := range a {
		a[j] = 1
	}
	p, e := Pack(a, 1)
	if e != nil {
		t.Fatal(e)
	}
	out, w := make([]int32, 1), make([]uint32, 512)
	if p.Mul1(out, nil, w) != ErrShape || p.Mul1(out, a, w[:511]) != ErrShape ||
		p.Mul1(nil, a, w) != ErrShape || (*Plan)(nil).Mul1(out, a, w) != ErrShape {
		t.Fatal("invalid buffers")
	}
}

func TestDigest(t *testing.T) {
	h := sha256.New()
	for _, m := range []int{1, 3, 31, 64, 257} {
		a := make([]int8, 128*m)
		for i := range m {
			n := [8]int{0, 30, 31, 33, 44, 1, 96, 128}[i%8]
			for j := range n {
				a[128*i+(19*i+37*j)%128] = int8(2*((i+7*j)%2) - 1)
			}
		}
		p := check(t, a)
		h.Write(p.data)
		var b [128]int8
		for j := range b {
			b[j] = int8(83*j + 39)
		}
		dst := make([]int32, m)
		if e := p.Mul1(dst, b[:], make([]uint32, p.WorkLen1())); e != nil {
			t.Fatal(e)
		}
		for _, v := range dst {
			h.Write(binary.LittleEndian.AppendUint32(nil, uint32(v)))
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "750a82863f0bc54bea2bed3286eaf28ba02df28a0f7224c3c8f89279fd524da6" {
		t.Fatalf("stream or result changed: %s", got)
	}
}

func TestOptimal(t *testing.T) {
	// Put terms into as few full triples as possible. In particular n=30
	// saves 22 scan positions, n=21 saves 4, n=20 saves just one.
	for _, tc := range []struct {
		thirty, twentyOne, twenty, mandatory int
		gain                                 int
		promote                              bool
	}{
		{1, 0, 0, 0, 22, false},
		{39, 0, 0, 0, 858, false},
		{40, 0, 0, 0, 880, true},
		{39, 2, 3, 0, 869, false},
		{39, 3, 0, 0, 870, true},
		{0, 0, 1, 1, 1, true},
		{0, 0, 0, 1, 0, false},
	} {
		var a []int8
		for _, set := range [][2]int{{tc.thirty, 30}, {tc.twentyOne, 21}, {tc.twenty, 20}, {tc.mandatory, 31}, {1, 19}, {1, 0}} {
			for range set[0] {
				var row [128]int8
				for j := range set[1] {
					row[8*(j/6)+j%6] = int8(1 - 2*(j&1))
				}
				a = append(a, row[:]...)
			}
		}
		m := len(a) / 128
		base := check(t, a)
		q, e := PackOptimal(a, m)
		if e != nil {
			t.Fatal(e)
		}
		r, v := base.Cost()
		r2, v2 := q.Cost()
		gain := 0
		if tc.promote {
			gain = tc.gain
		}
		if r2+v2 > r+v || v-v2 != gain || (r2 == 870) != (tc.promote || tc.mandatory > 0) ||
			(q.Bytes() < base.Bytes()) != tc.promote || q.BackingBytes() != q.Bytes() {
			t.Fatalf("tc=%+v right=%d→%d scan=%d→%d sizes=%d→%d", tc, r, r2, v, v2, base.Bytes(), q.Bytes())
		}
		if !tc.promote && !bytes.Equal(base.data, q.data) {
			t.Fatal("unprofitable promotion")
		}
		if tc.promote && q.Stats().Short != 2 {
			t.Fatal("wrong local boundary")
		}
		var b [128]int8
		for j := range b {
			b[j] = int8(117*j + 33)
		}
		dst, want := make([]int32, m), make([]int32, m)
		if q.Mul1(dst, b[:], make([]uint32, q.WorkLen1())) != nil || base.Mul1(want, b[:], make([]uint32, base.WorkLen1())) != nil || !slices.Equal(dst, want) {
			t.Fatalf("product mismatch %+v", tc)
		}
	}
}

func TestEveryTriple(t *testing.T) {
	for x := int8(-1); x <= 1; x++ {
		for y := int8(-1); y <= 1; y++ {
			for z := int8(-1); z <= 1; z++ {
				var row [128]int8
				for i := range row {
					row[i] = 1
				}
				for g := range 8 {
					copy(row[16*g:], []int8{x, y, z, x, y, z, x, y})
				}
				check(t, row[:])
			}
		}
	}
}

// TestDevelopment is opt-in because the panel files are generated locally.
// It verifies both packers against the independent Python encoder and each
// of the four stored product columns.
func TestDevelopment(t *testing.T) {
	if os.Getenv("TRITFEW_FIXTURES") != "1" {
		t.Skip("set TRITFEW_FIXTURES=1 with the 26 book panels available")
	}
	index, err := os.Open("../../results/row-order/book/cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	cases, err := csv.NewReader(index).ReadAll()
	if err != nil || len(cases) != 27 {
		t.Fatalf("book index: %v", err)
	}
	h := sha256.New()
	for _, entry := range cases[1:] {
		name := entry[0]
		if !strings.HasPrefix(name, "book-") || filepath.Base(name) != name {
			t.Fatal(name)
		}
		m, err := strconv.Atoi(entry[2])
		if err != nil || m < 1 || m > 4096 {
			t.Fatal("book shape")
		}
		data, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if err != nil {
			t.Fatal(err)
		}
		mid := 64 + 128*m
		if len(data) < mid+512+16*m || fmt.Sprintf("%x", sha256.Sum256(data)) != entry[13] {
			t.Fatal("book hash", name)
		}
		a := make([]int8, 128*m)
		for j := range a {
			a[j] = int8(data[64+j])
		}
		for _, fn := range []func([]int8, int) (*Plan, error){Pack, PackOptimal} {
			p, err := fn(a, m)
			if err != nil {
				t.Fatal(name, err)
			}
			right, scan := p.Cost()
			for _, v := range []int{p.Bytes(), right, scan} {
				h.Write(binary.LittleEndian.AppendUint32(nil, uint32(v)))
			}
			h.Write(p.data)
			w, dst := make([]uint32, p.WorkLen1()), make([]int32, m)
			for c := range 4 {
				var b [128]int8
				for j := range b {
					b[j] = int8(data[mid+j*4+c])
				}
				if err := p.Mul1(dst, b[:], w); err != nil {
					t.Fatal(name, err)
				}
				for j, y := range dst {
					if int32(binary.LittleEndian.Uint32(data[mid+512+j*16+c*4:])) != y {
						t.Fatalf("case %s row %d column %d", name, j, c)
					}
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "5908d29820d9ffc2c74f6c879e4cbf6613723b1d7281119f0701766cd3212a20" {
		t.Fatalf("Python stream/cost mismatch: %s", got)
	}
}
