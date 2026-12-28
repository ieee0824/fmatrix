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

// Match Python's row-by-row reconstruction including each complete
// header, the inter-stream boundary, and all 4m signed outputs.
func TestRibbonAudit(t *testing.T) {
	if os.Getenv("FMATRIX_RIBBON_AUDIT") != "1" {
		t.Skip("optional matrix fixtures")
	}
	load := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		r, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return r[1:]
	}
	digest := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	cases, plans := load("ribbon/cases"), load("ribbon/plans")
	if len(cases) != 42 || len(plans) != 8*len(cases) {
		t.Fatal("incomplete inputs")
	}
	total := 0
	for i, r := range cases {
		c := r[0]
		m, e := strconv.Atoi(r[1])
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		end := 64 + 128*m + 512
		at := end + (16*m+31)&^31
		if e != nil || len(raw) < at+arbor.Size*arbor.Choices || digest(raw[64:end]) != r[7] || digest(raw[end:end+16*m]) != r[8] ||
			digest(raw[at:at+arbor.Size*arbor.Choices]) != r[15] {
			t.Fatal(c, "invalid inputs")
		}
		rec := (*arbor.Recipe)(raw[at+arbor.Center*arbor.Size:])
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		for j := range b {
			b[j] = int8(raw[end-512+j])
		}
		dst := make([]int32, 4*m)
		var w [512]uint32
		hint := int(binary.LittleEndian.Uint32(raw[at:]))
		for mode := RibbonPlain; mode <= RibbonGreedy; mode++ {
			x := plans[8*i+int(mode)]
			p, err := PackRibbon(a, m, 128, mode, rec, hint)
			if err != nil || x[0] != c || x[1] != [...]string{"plain", "single", "lines", "repeat", "together", "cross", "expand", "greedy"}[mode] || strconv.Itoa(hint) != r[17] || strconv.Itoa(p.Bytes()) != x[2] || digest(p.data) != x[3] {
				t.Fatal(c, "packed data", mode, err)
			}
			for j := range dst {
				dst[j] = 0x7fffffff
			}
			if err = p.Mul4(dst, b, w[:]); err != nil {
				t.Fatal(err)
			}
			for j, z := range dst {
				if z != int32(binary.LittleEndian.Uint32(raw[end+4*j:])) {
					t.Fatal(c, mode, j)
				}
			}
			total += len(dst)
		}
	}
	if total != 9277568 {
		t.Fatal("outputs", total)
	}
	t.Log("conversions", 8*len(cases), "scalar outputs", total)
}
