//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
)

// This oracle alone materializes the halfwords. The candidate packs a
// separate stream directly from A.
func byteBookReference(t *testing.T, p *TritBook) []byte {
	t.Helper()
	lo, hi := 4*p.updates, len(p.data)
	head := slices.Clone(p.data[:lo:lo])
	var tail []byte
	banks, signs := 1, 2
	if p.WorkLen4() > 512 {
		banks = 2
	}
	if p.dual {
		signs = 1
	}
	for range p.m {
		var parts [4][]byte
		for sign := range signs {
			hi--
			for range 128 - int(p.data[hi]) {
				id := int(binary.LittleEndian.Uint16(p.data[lo:])) / 8
				lo += 2
				where := id / 256
				if !p.dual && sign == 0 {
					where = 2*banks - 1 - where
				}
				parts[where] = append(parts[where], byte(id))
			}
		}
		for _, ids := range parts[:banks*signs] {
			n := len(ids) &^ 3
			if len(ids) < 8 {
				n = 0
				tail = append(tail, byte(255-len(ids)))
			} else {
				tail = append(tail, byte(131-len(ids)))
			}
			head = append(head, ids[:n]...)
			tail = append(tail, ids[n:]...)
		}
	}
	if lo != hi {
		t.Fatal("halfword stream")
	}
	slices.Reverse(tail)
	return append(head, tail...)
}

func checkByteBook(t *testing.T, a, b []int8, dual bool, slots, size int, prog []byte) (*TritByteBook, []int32) {
	t.Helper()
	m := len(a) / 128
	old, err := PackTritBook(a, m, 128, BookTile, dual, slots, size, prog, nil)
	if err != nil {
		t.Fatal("original", err)
	}
	p, err := PackTritByteBook(a, m, 128, dual, slots, size, prog)
	if err != nil {
		t.Fatal("byte book", err)
	}
	if p.BackingBytes() != p.Bytes() || old.WorkLen4() != p.WorkLen4() ||
		!bytes.Equal(byteBookReference(t, old), p.data) {
		t.Fatal("byte encoding", m, dual, slots, size)
	}
	w := make([]uint32, p.WorkLen4()+1)
	got, want := make([]int32, 4*m+2), make([]int32, 4*m)
	got[0], got[len(got)-1], w[len(w)-1] = 317, -801, 322
	if old.Mul4(want, b, w[:len(w)-1]) != nil {
		t.Fatal("original mul")
	}
	for j := range w[:len(w)-1] {
		w[j] = 0x51dd5af0
	}
	if p.Mul4(got[1:1+4*m], b, w[:len(w)-1]) != nil ||
		!slices.Equal(got[1:1+4*m], want) || got[0] != 317 || got[len(got)-1] != -801 ||
		w[len(w)-1] != 322 {
		t.Fatal("product or guard", m, dual, slots, size)
	}
	if p.Mul4(got[1:1+4*m], b, w[:len(w)-2]) != ErrShape {
		t.Fatal("short table")
	}
	return p, got[1 : 1+4*m]
}

func TestTritByteBook(t *testing.T) {
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8(19*i + 79)
	}
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
	}
	for _, dual := range []bool{false, true} {
		headers, limit := 2, 256
		if dual {
			headers, limit = 1, 128
		}
		for _, slots := range []int{128, limit, limit + 1, 2 * limit} {
			for _, m := range []int{1, 15, 16, 17, 129, 4096} {
				a := make([]int8, m*128+1)[1:]
				terms := 0
				for i := range m {
					for j := range i % 129 {
						a[128*i+j] = 1 - 2*int8((i+j)&1)
						terms++
					}
				}
				size := headers*m + 2*terms
				p, _ := checkByteBook(t, a, b, dual, slots, size, nil)
				if m == 17 {
					w, dst := make([]uint32, p.WorkLen4()), make([]int32, 4*m)
					if alloc := testing.AllocsPerRun(16, func() {
						if p.Mul4(dst, b, w) != nil {
							t.Fatal("mul")
						}
					}); alloc != 0 {
						t.Fatal("mul allocations", alloc)
					}
				}
				for _, delta := range []int{-2, -1, 1, 2} {
					if _, err := PackTritByteBook(a, m, 128, dual, slots, size+delta, nil); err != ErrShape {
						t.Fatal("original size accepted", size, delta)
					}
				}
			}
			// One subtraction into the last slot or, for a full initial
			// table, back into the first source after consumption.
			a := make([]int8, 17*128)
			for i := range 17 {
				v := int8(1 - 2*(i&1))
				a[128*i], a[128*i+1], a[128*i+127] = v, -v, -v
			}
			dest := slots - 1
			if slots == 128 {
				dest = 0
			}
			op := uint32(1<<9 | 1<<19 | dest<<23)
			if dual {
				op = uint32(3<<9 | 2*dest<<23)
			}
			prog := binary.LittleEndian.AppendUint32(nil, op)
			p, actual := checkByteBook(t, a, b, dual, slots, 4+(headers+4)*17, prog)
			for i, v := range actual {
				j := i & 3
				want := int32(1-2*((i/4)&1)) * (int32(b[j]) - int32(b[4+j]) - int32(b[508+j]))
				if v != want {
					t.Fatal("scalar", i, v, want)
				}
			}
			saved := slices.Clone(p.data)
			clear(prog)
			clear(a)
			if !bytes.Equal(saved, p.data) {
				t.Fatal("caller alias")
			}
		}
	}
}

func TestTritByteBookReject(t *testing.T) {
	a := make([]int8, 128)
	a[0] = 1
	for _, bad := range []uint32{0, 1<<9 | 1<<18, 128<<9 | 128<<23, 1<<9 | 256<<23, 1 << 9} {
		prog := binary.LittleEndian.AppendUint32(nil, bad)
		if _, err := PackTritByteBook(a, 1, 128, false, 256, 8, prog); err != ErrShape {
			t.Fatal("bad program or live overwrite", bad)
		}
	}
	for _, bad := range []int8{-128, -2, 2, 127} {
		a[0] = bad
		if _, err := PackTritByteBook(a, 1, 128, true, 128, 3, nil); err != ErrShape {
			t.Fatal("invalid trit")
		}
	}
}

func TestTritByteBookExtraHeaders(t *testing.T) {
	// The physical destination lies in bank 1. A signed two-bank row
	// needs four headers even though only one of its lists is nonempty.
	const m = 17
	a, b := make([]int8, 128*m), make([]int8, 512)
	for i := range m {
		a[128*i], a[128*i+1] = 1, 1
	}
	b[0], b[4] = -128, 127
	prog := binary.LittleEndian.AppendUint32(nil, 1<<9|256<<23)
	p, got := checkByteBook(t, a, b, false, 257, 4+4*m, prog)
	if p.Bytes() != 4+5*m || got[0] != -1 {
		t.Fatal("wide single-term example", p.Bytes(), got[0])
	}
}

func TestTritByteBookAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TRIT_BYTEBOOK_AUDIT") != "1" {
		t.Skip("optional local development frames")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/book/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		records, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return records[1:]
	}
	num := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	panels, plans := read("cases"), read("plans")
	if len(panels) != 26 || len(plans) != 520 {
		t.Fatal("development roster")
	}
	hash := sha256.New()
	var answers int
	for i, panel := range panels {
		m := num(panel[2])
		f, err := os.ReadFile("../../build/row-groups-inputs/" + panel[0] + ".pmm1")
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(f)) != panel[13] {
			t.Fatal(panel[0], "frame", err)
		}
		in := make([]int8, 128*m+512)
		for j := range in {
			in[j] = int8(f[64+j])
		}
		y := 64 + len(in)
		hints := y + ((16*m + 31) &^ 31)
		for _, n := range [...]int{16, 18, 17, 19} {
			rec := plans[20*i+n]
			off := hints + num(rec[12])
			program := f[off : off+4*num(rec[11])]
			p, got := checkByteBook(t, in[:128*m], in[128*m:], rec[9] == "1", num(rec[10]), num(rec[7]), program)
			hash.Write(p.data)
			for j, v := range got {
				if v != int32(binary.LittleEndian.Uint32(f[y+4*j:])) {
					t.Fatal(panel[0], rec[1], j, "answer")
				}
			}
			answers += len(got)
		}
	}
	const digest = "9d9d565ca977a2c541afa79d2c73313a2882cc766dd8500272e9ae7b2e1d52df"
	if answers != 555808 || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		t.Fatalf("development answers %d or digest %x", answers, hash.Sum(nil))
	}
	t.Logf("%d components, byte-book SHA256 %x", answers, hash.Sum(nil))
}
