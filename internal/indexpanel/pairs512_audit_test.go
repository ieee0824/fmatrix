package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"os"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
)

func TestPairs512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_PAIRS512_AUDIT") != "1" {
		t.Skip("optional matrix fixtures")
	}
	names := [...]string{"four", "old3", "empty3", "oldtop", "serial", "half", "triple", "top", "join8", "save8", "batch"}
	read := func(file string) [][]string {
		f, e := os.Open("../../results/row-order/pairs512/" + file + ".csv")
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
	digest := func(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != 42 || len(plans) != 42*len(names) {
		t.Fatal("roster")
	}
	total := 0
	for i, c := range cases {
		m, e := strconv.Atoi(c[1])
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + (16*m+31)&^31
		if e != nil || len(raw) < at+4*arbor.Size || digest(raw[64:end]) != c[7] || digest(raw[end:end+16*m]) != c[8] ||
			digest(raw[at:at+4*arbor.Size]) != c[15] {
			t.Fatal(c[0], "digest", e)
		}
		book := raw[at : at+4*arbor.Size]
		r := (*arbor.Recipe)(book[2*arbor.Size:])
		before, after := int(binary.LittleEndian.Uint32(book)), int(binary.LittleEndian.Uint32(book[4:]))
		n := int(binary.LittleEndian.Uint16(book[8:]))
		if strconv.Itoa(before) != c[17] || strconv.Itoa(after) != c[20] || strconv.Itoa(n) != c[19] {
			t.Fatal(c[0], "book")
		}
		extra := book[10 : 10+2*n]
		a, b := make([]int8, m*128), make([]int8, 512)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		for j := range b {
			b[j] = int8(raw[end-512+j])
		}
		dst := make([]int32, 4*m)
		var w [1024]uint32
		for mode, label := range names {
			p, err := PackPairs512(a, m, 128, Pairs512Mode(mode), r, extra, before, after)
			row := plans[i*len(names)+mode]
			if err != nil {
				t.Fatal(c[0], label, err)
			}
			if row[0] != c[0] || row[1] != label || strconv.Itoa(p.Bytes()) != row[2] || digest(p.data) != row[3] ||
				strconv.Itoa(p.BackingBytes()) != row[4] || strconv.Itoa(p.WorkLen4()/2-129) != row[5] {
				t.Fatal(c[0], label, p.Bytes(), p.BackingBytes(), digest(p.data), row)
			}
			for j := range dst {
				dst[j] = 0x7fffffff
			}
			if e := p.Mul4(dst, b, w[:p.WorkLen4()]); e != nil {
				t.Fatal(e)
			}
			for j, x := range dst {
				if x != int32(binary.LittleEndian.Uint32(raw[end+4*j:])) {
					t.Fatal(c[0], label, j, x)
				}
			}
			total += len(dst)
		}
	}
	t.Log("streams", len(plans), "int32 outputs", total)
}
