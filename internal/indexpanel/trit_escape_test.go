package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTritEscapeWire(t *testing.T) {
	// Short, exception, signed double change, copy. Check both signed extremes
	// in the last column and a high-end word which starts off alignment.
	a := make([]int8, 4*128)
	a[0], a[127] = 1, -1
	for j := range 128 {
		a[128+j] = 1
	}
	copy(a[256:], a[128:256])
	a[256+127] = -1
	copy(a[384:], a[256:384])
	h := []byte{0, 0, 0, 0, 1, 0, 1, 0}
	p, e := PackTritEscape(a, 4, 128, h)
	want := append(bytes.Repeat([]byte{0xaa}, 28),
		0, 224, 255, 255, 0, 253, 0xaa, 0xaa, 0xaa, 0xaa, 255, 0, 221)
	if e != nil || !bytes.Equal(p.data, want) || p.Bytes() != len(want) ||
		p.BackingBytes() != len(want) || p.WorkLen4() != 512 {
		t.Fatalf("%+v %v want %x", p, e, want)
	}
	for _, size := range []int{0, 1, len(want) - 1, len(want), len(want) + 1} {
		b := bytes.Repeat([]byte{0xf1}, size+2)
		n := tritEscapePack(b[1:size+1:size+1], a, 4, h)
		if (size == len(want)) != (n == size) || size != len(want) && n != -1 ||
			b[0] != 0xf1 || b[size+1] != 0xf1 {
			t.Fatalf("cursor guards size=%d got=%d", size, n)
		}
	}
}

func TestTritEscapeLimits(t *testing.T) {
	for _, n := range []int{0, 1, 30, 31, 32, 128} {
		a := make([]int8, 256)
		for j := range n {
			a[128+j] = -1
		}
		for _, common := range []int{0, min(1, n), min(2, n), n} {
			copy(a[:128], a[128:128+common])
			t0, d := tritEscapeChoose(a, 1, 1)
			if n-common < n && n-common <= 30 {
				if t0 != n-common || d != 1 {
					t.Fatalf("rejected n=%d common=%d", n, common)
				}
			} else if t0 != n || d != 0 {
				t.Fatalf("accepted n=%d common=%d", n, common)
			}
			p, e := PackTritEscape(a, 2, 128, []byte{0, 0, 1, 0})
			if e != nil || p.Bytes() != min(32, 1+common)+min(32, 1+d+t0) {
				t.Fatalf("size n=%d common=%d p=%+v e=%v", n, common, p, e)
			}
			clear(a[:128])
		}
	}
	a := make([]int8, 128*257)
	for j := range 128 {
		a[j], a[256*128+j] = 1, 1
	}
	h := make([]byte, 2*257)
	h[len(h)-1] = 1
	p, e := PackTritEscape(a, 257, 128, h)
	if e != nil || p.data[28] != 255 || p.data[29] != 224 {
		t.Fatalf("distance 256: %+v %v", p, e)
	}
}

// A row with n entries equal to +1 has maximum L1 distance 128+n
// from an earlier trit row. Walk to that distance one unit at a time.
func TestTritEscapeAllWidths(t *testing.T) {
	for n := 0; n <= 128; n++ {
		var a [256]int8
		for j := range n {
			a[j], a[128+j] = 1, 1
		}
		for u := 0; u <= 128+n; u++ {
			width, d := tritEscapeChoose(a[:], 1, 1)
			want := min(32, 1+n, 2+u)
			if min(32, 1+d+width) != want || (d == 1) != (u < n && u <= 30) {
				t.Fatalf("n=%d u=%d got t=%d d=%d want %d B", n, u, width, d, want)
			}
			if u < 2*n {
				a[u/2]--
			} else if u < 128+n {
				a[u-n]--
			}
		}
	}
}

func TestTritEscapeProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 31, 32, 129, 257, 4096} {
		a, h := make([]int8, 128*m), make([]byte, 2*m)
		for i := range m {
			row := a[128*i : 128*i+128]
			switch {
			case i < 129:
				for j := range i {
					row[(37*j+19*i)&127] = int8(2*((j+i)&1) - 1)
				}
			case i&7 == 0:
				for j := range row {
					row[j] = int8(2*((i>>3)&1) - 1)
				}
			default:
				d := 1 + (i*19)%min(256, i)
				binary.LittleEndian.PutUint16(h[2*i:], uint16(d))
				copy(row, a[128*(i-d):128*(i+1-d)])
				for j := range i % 18 {
					row[(j*19+i)&127] *= -1
				}
			}
		}
		for _, hint := range [][]byte{nil, h} {
			b0, h0 := slices.Clone(a), bytes.Clone(hint)
			p, e := PackTritEscape(a, m, 128, hint)
			if e != nil || p.Bytes() > 32*m || p.Bytes() != p.BackingBytes() ||
				!slices.Equal(a, b0) || !bytes.Equal(h0, hint) {
				t.Fatalf("bad pack m=%d error=%v", m, e)
			}
			stream := bytes.Clone(p.data)
			for pass := range 2 {
				b := make([]int8, 512)
				for j := range 128 {
					b[4*j], b[4*j+1] = -128, 127
					b[4*j+2], b[4*j+3] = int8(119*j+21*pass), int8(37*j-129*pass)
				}
				const guard = 0x61f5918d
				input := slices.Clone(b)
				dst := make([]int32, 4*m+2)
				w := make([]uint32, 514)
				dst[0], dst[4*m+1], w[0], w[513] = guard, guard, guard, guard
				if e := p.Mul4(dst[1:4*m+1], b, w[1:513]); e != nil {
					t.Fatal(e)
				}
				if dst[0] != guard || dst[4*m+1] != guard || w[0] != guard || w[513] != guard ||
					!bytes.Equal(p.data, stream) || !slices.Equal(b, input) {
					t.Fatal("input or guard modified")
				}
				for i := range m {
					var want [4]int32
					for j, x := range a[i*128 : i*128+128] {
						for k := range 4 {
							want[k] += int32(x) * int32(b[j*4+k])
						}
					}
					if !slices.Equal(want[:], dst[1+4*i:5+4*i]) {
						t.Fatalf("m=%d i=%d pass=%d got %v want %v", m, i, pass, dst[1+4*i:5+4*i], want)
					}
				}
			}
		}
	}
}

func TestTritEscapeReject(t *testing.T) {
	for _, shape := range [][2]int{{0, 128}, {4097, 128}, {3, 129}, {2, 128}} {
		if _, e := PackTritEscape(make([]int8, 128), shape[0], shape[1], nil); e != ErrShape {
			t.Fatalf("accepted %v", shape)
		}
	}
	for _, h := range [][]byte{{0}, {0, 0, 0}, {1, 0, 0, 0}, {0, 0, 2, 0}, {0, 0, 0, 0, 0}} {
		if _, e := PackTritEscape(make([]int8, 256), 2, 128, h); e != ErrShape {
			t.Fatalf("accepted hints %v", h)
		}
	}
	h := make([]byte, 2*258)
	binary.LittleEndian.PutUint16(h[2*257:], 257)
	if _, e := PackTritEscape(make([]int8, 128*258), 258, 128, h); e != ErrShape {
		t.Fatal("distance 257")
	}
	for _, bad := range []int8{-128, -2, 2, 127} {
		a := make([]int8, 256)
		for j := range a {
			a[j] = 1
		}
		a[255] = bad
		for _, hint := range [][]byte{nil, {0, 0, 1, 0}} {
			if _, e := PackTritEscape(a, 2, 128, hint); e != ErrShape {
				t.Fatalf("accepted %d", bad)
			}
		}
	}
	p, e := PackTritEscape(make([]int8, 128), 1, 128, nil)
	if e != nil {
		t.Fatal(e)
	}
	out, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, 512)
	if (*TritEscape)(nil).Mul4(out, b, w) != ErrShape || p.Mul4(out[:3], b, w) != ErrShape ||
		p.Mul4(out, b[:511], w) != ErrShape || p.Mul4(out, b, w[:511]) != ErrShape {
		t.Fatal("bad destination, right panel or scratch")
	}
}

// Set FMATRIX_ESCAPE_FIXTURES=1 for the 26 R16 development inputs. The two
// digests are computed from the independent encoder in tools/trit_escape.py.
func TestTritEscapeDevelopment(t *testing.T) {
	if os.Getenv("FMATRIX_ESCAPE_FIXTURES") != "1" {
		t.Skip("needs local book development frames")
	}
	read := func(file string) [][]string {
		f, e := os.Open("../../results/row-order/book/" + file + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		records, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return records[1:]
	}
	plans := map[string][]string{}
	for _, x := range read("plans") {
		if x[1] == "ref2" {
			plans[x[0]] = x
		}
	}
	cases := read("cases")
	if len(cases) != 26 || len(plans) != 26 {
		t.Fatal("development input count")
	}
	sums := [2]hash.Hash{sha256.New(), sha256.New()}
	for _, r := range cases {
		name := r[0]
		m, e := strconv.Atoi(r[2])
		if e != nil || m < 1 || m > 4096 || filepath.Base(name) != name || !strings.HasPrefix(name, "book-") {
			t.Fatal("development input shape or name")
		}
		data, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != r[13] {
			t.Fatalf("%s frame: %v", name, e)
		}
		plan := plans[name]
		if plan == nil || plan[11] != "0" {
			t.Fatalf("%s plan", name)
		}
		off, e := strconv.Atoi(plan[12])
		if e != nil {
			t.Fatal(e)
		}
		pos := 576 + 128*m + ((16*m + 31) &^ 31) + off
		h := data[pos : pos+2*m]
		if fmt.Sprintf("%x", sha256.Sum256(h)) != plan[15] {
			t.Fatalf("%s hints", name)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(data[64+i])
		}
		for i := range b {
			b[i] = int8(data[64+len(a)+i])
		}
		expected := data[576+len(a):]
		for which, hint := range [][]byte{nil, h} {
			p, e := PackTritEscape(a, m, 128, hint)
			if e != nil || p.Bytes() > 32*m || p.Bytes() != p.BackingBytes() {
				t.Fatalf("%s retained size: %v", name, e)
			}
			v := sha256.Sum256(p.data)
			sums[which].Write([]byte(name + "\x00"))
			sums[which].Write(v[:])
			dst := make([]int32, 4*m)
			if e := p.Mul4(dst, b, make([]uint32, 512)); e != nil {
				t.Fatal(e)
			}
			for j, v := range dst {
				if uint32(v) != binary.LittleEndian.Uint32(expected[4*j:]) {
					t.Fatalf("%s mode=%d lane=%d", name, which, j)
				}
			}
		}
	}
	for i, want := range []string{"8f88fba041f1adab3c33cc601ea3aa52cccb52d44a167d46e5b4cc234d0b1cc1", "9847cc5f642c475aa7518795c9c8a0a61745e1d191539d8f04fbaadd3364c3f2"} {
		if got := fmt.Sprintf("%x", sums[i].Sum(nil)); got != want {
			t.Fatalf("mode=%d digest %s", i, got)
		}
	}
}
