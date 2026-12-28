//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
)

func TestTritBookProgram(t *testing.T) {
	a := make([]int8, 256)
	a[0], a[1], a[128], a[129] = 1, -1, -1, 1
	for _, kind := range []TritBookSource{BookBasis, BookTile} {
		for _, dual := range []bool{false, true} {
			op, size := uint32(1<<9|1<<19|128<<23), 8
			if dual {
				op, size = 3<<9|256<<23, 6
			}
			program := binary.LittleEndian.AppendUint32(nil, op)
			p, e := PackTritBook(a, 2, 128, kind, dual, 129, 4+size, program, nil)
			if e != nil {
				t.Fatal(kind, dual, e)
			}
			before := slices.Clone(p.data)
			clear(program)
			b, dst, w := make([]int8, 512), make([]int32, 9), make([]uint32, p.WorkLen4()+1)
			for j := range 7 {
				for i := range b {
					b[i] = int8(i*31 + j*43 + 128)
				}
				if p.Mul4(dst[:8], b, w[:p.WorkLen4()]) != nil || dst[8] != 0 || w[p.WorkLen4()] != 0 || !slices.Equal(before, p.data) {
					t.Fatal("guard")
				}
				for col := range 4 {
					if dst[col] != int32(b[col])-int32(b[4+col]) || dst[col+4] != -dst[col] {
						t.Fatal(kind, dual, dst)
					}
				}
			}
			if testing.AllocsPerRun(10, func() {
				if p.Mul4(dst[:8], b, w) != nil {
					t.Fatal("multiply")
				}
			}) != 0 {
				t.Fatal("alloc")
			}
			if p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[:8], b[1:], w) != ErrShape || p.Mul4(dst[:8], b, w[:p.WorkLen4()-1]) != ErrShape {
				t.Fatal("invalid shape")
			}
		}
	}
	if (*TritBook)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("missing")
	}
	for _, op := range []uint32{1 << 18, 1 << 20, 1 << 21, 1 << 22, 128, 128 << 9, 200 << 23, 0} {
		prog := binary.LittleEndian.AppendUint32(nil, op)
		if _, ok := bookCommands(prog, 129, false, false); ok {
			t.Fatal("bad word", op)
		}
	}
	for _, op := range []uint32{1, 1 << 23, 1 << 19, 256, 256 << 9, 258 << 23} {
		if _, ok := bookCommands(binary.LittleEndian.AppendUint32(nil, op), 129, true, true); ok {
			t.Fatal("dual", op)
		}
	}
	for _, v := range [][]byte{{0}, make([]byte, 4*4097)} {
		if _, ok := bookCommands(v, 128, false, true); ok {
			t.Fatal("length")
		}
	}
	if _, e := PackTritBook(a, 2, 128, BookBasis, false, 128, 12, nil, []byte{0}); e != ErrShape {
		t.Fatal("unused hints")
	}
	a[255] = -2
	if _, e := PackTritBook(a, 2, 128, BookBasis, false, 128, 12, nil, nil); e != ErrShape {
		t.Fatal("bad A")
	}
}

func TestBookAudit(t *testing.T) {
	if os.Getenv("FMATRIX_BOOK_AUDIT") != "1" {
		t.Skip("optional local book frames")
	}
	auditBook(t, "book", 26, 34738)
}

func TestBookHold(t *testing.T) {
	if os.Getenv("FMATRIX_HOLD_AUDIT") != "1" {
		t.Skip("optional local held-out frames")
	}
	auditBook(t, "hold", 30, 66494)
}

func auditBook(t *testing.T, family string, wantPanels, wantRows int) {
	t.Helper()
	read := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/" + family + "/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		rows, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return rows[1:]
	}
	value := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	signed := func(v []byte) []int8 {
		b := make([]int8, len(v))
		for j, x := range v {
			b[j] = int8(x)
		}
		return b
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != wantPanels || len(plans) != 20*wantPanels {
		t.Fatal("roster")
	}
	total, layouts := 0, 0
	for ci, r := range cases {
		c, m := r[0], value(r[2])
		data, e := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		if e != nil {
			t.Fatal(e)
		}
		if hash(data) != r[13] {
			t.Fatal("frame")
		}
		b0 := 64 + 128*m
		y0 := b0 + 512
		h0 := y0 + ((16*m + 31) &^ 31)
		a, b := signed(data[64:b0]), signed(data[b0:y0])
		want, h := data[y0:y0+16*m], data[h0:h0+value(r[11])]
		for id := 9; id < 20; id++ {
			rec := plans[ci*20+id]
			n := rec[1]
			kind := BookBasis
			if id >= 16 {
				kind = BookTile
			} else if id >= 13 {
				kind = BookLUT
			}
			size, slots, count, off, nb := value(rec[7]), value(rec[10]), value(rec[11]), value(rec[12]), value(rec[13])
			hint := h[off : off+4*count+nb]
			program, extra := hint[:4*count], hint[4*count:]
			if hash(program) != rec[14] || hash(extra) != rec[15] {
				t.Fatal(c, n, "hints")
			}
			v, e := PackTritBook(a, m, 128, kind, rec[9] == "1", slots, size, program, extra)
			if e != nil {
				t.Fatal(c, n, "pack", e)
			}
			if v.Bytes() != size || v.BackingBytes() != size || v.WorkLen4()*4 != value(rec[8]) || hash(v.data) != rec[16] {
				t.Fatal(c, n, "layout", hash(v.data))
			}
			out := make([]int32, 4*m)
			if e := v.Mul4(out, b, make([]uint32, v.WorkLen4())); e != nil {
				t.Fatal(c, n, e)
			}
			for i, x := range out {
				if int32(binary.LittleEndian.Uint32(want[4*i:])) != x {
					t.Fatal(c, n, i, x)
				}
			}
			total += len(out)
			layouts++
		}
	}
	if total != 4*wantRows*11 || layouts != 11*wantPanels {
		t.Fatal(total, layouts)
	}
	t.Log("layouts", layouts, "answers", total)
}
