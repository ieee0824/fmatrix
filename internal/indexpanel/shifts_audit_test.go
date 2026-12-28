package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

// Read the compressed byte stream, not the planner's internal counters.
func shiftHeaders(t *testing.T, p *SignedWindow) [][2]int {
	t.Helper()
	res := make([][2]int, p.m)
	a, b := p.streams()
	hi, lo := len(a), 0
	for i := range res {
		at := 0
		if len(b) > 0 {
			hi--
			at = 2 * int(a[hi])
		}
		for j := range 2 {
			var h byte
			if len(b) > 0 {
				h = b[at+j]
			} else {
				hi--
				h = a[hi]
			}
			n := int(h&31)*4 + int(h>>5)
			res[i][j] = n
			hi -= n % 4
			lo += n &^ 3
			if hi < lo || n > 64 {
				t.Fatal("bad header", i, h)
			}
		}
	}
	if hi != lo {
		t.Fatal("unconsumed words")
	}
	return res
}

func TestShiftAudit(t *testing.T) {
	if os.Getenv("FMATRIX_SHIFT_AUDIT") != "1" {
		t.Skip("requires the 45 local input fixtures")
	}
	table, e := os.Open("../../results/row-order/overlap/cases.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer table.Close()
	rows, e := csv.NewReader(table).ReadAll()
	if e != nil || len(rows) != 46 {
		t.Fatal(e)
	}
	var count, better [4]int
	var total int
	for _, r := range rows[1:] {
		key := r[0]
		m, e := strconv.Atoi(r[1])
		if e != nil || m <= 0 || m > 16384 {
			t.Fatal("shape", key)
		}
		src, e := os.ReadFile("../../build/row-groups-inputs/" + key + ".pmm1")
		end := 64 + 128*m + 512
		if e != nil || len(src) < end+16*m || fmt.Sprintf("%x", sha256.Sum256(src[64:end])) != r[7] ||
			fmt.Sprintf("%x", sha256.Sum256(src[end:end+16*m])) != r[8] {
			t.Fatal("fixture", key, e)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for j := range a {
			a[j] = int8(src[64+j])
		}
		for j := range b {
			b[j] = int8(src[end-512+j])
		}
		g, e := PackSignedWindow(a, m, 128, WindowAligned)
		if e != nil {
			t.Fatal(e)
		}
		o, e := PackSignedWindow(a, m, 128, WindowTuned)
		if e != nil {
			t.Fatal(e)
		}
		for _, matched := range []struct {
			mode ShiftMode
			plan *SignedWindow
		}{{ShiftBypass, g}, {ShiftPath, o}} {
			got, err := PackShifts(a, m, 128, matched.mode)
			if err != nil || !bytes.Equal(got.data, matched.plan.data) {
				t.Fatal("control drift", key, matched.mode, err)
			}
		}
		base, want := shiftHeaders(t, g), shiftHeaders(t, o)
		for mode := ShiftSingle; mode <= ShiftCached; mode++ {
			p, e := PackShifts(a, m, 128, mode)
			if e != nil {
				t.Fatal(e)
			}
			dst := make([]int32, m*4)
			if e = p.Mul4(dst, b, make([]uint32, p.WorkLen4())); e != nil {
				t.Fatal(e)
			}
			for i, x := range dst {
				if x != int32(binary.LittleEndian.Uint32(src[end+4*i:])) {
					t.Fatal("product", key, mode, i)
				}
			}
			for i, x := range shiftHeaders(t, p) {
				if x[0]+x[1] != want[i][0]+want[i][1] {
					t.Fatal("length", key, mode, i)
				}
				if mode >= ShiftLocal && x != want[i] {
					t.Fatal("optimum", key, mode, i)
				}
				d := max(want[i][1]-base[i][1], base[i][1]-want[i][1])
				if d == 1 && x != want[i] {
					t.Fatal("missed single move", key, mode, i)
				}
				if x != base[i] {
					if (x[0]&3)+(x[1]&3) > 3 {
						t.Fatal("partial move", key, mode, i)
					}
					better[mode]++
				}
				count[mode]++
			}
		}
		total += m
	}
	if total != 306815 || count != [4]int{total, total, total, total} || better[ShiftLocal] != 35054 || better[ShiftCached] != 35054 {
		t.Fatal(total, count, better)
	}
	t.Logf("%d rows, %d outputs, improvements %v", total, 16*total, better)
}
