//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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

	"fmatrix/internal/arbor"
)

func emitValidationRow(ids ...byte) []byte {
	return append([]byte{1, 0, 0, 1, byte(len(ids)), 0, 0, 0}, ids...)
}

// A full table. Slot 129 is {0,1}. Slots 130 and 131 are invalid
// because 130 combines 0 with 129, and 131 depends on 130.
func emitValidationRecipe() *arbor.Recipe {
	r := &arbor.Recipe{127}
	for i := range r.Count() {
		r[arbor.Header+2*i], r[arbor.Header+2*i+1] = byte(i), byte(i+1)
	}
	r[20], r[21], r[22], r[23] = 0, 128, 2, 129
	return r
}

func TestValidateEmitRows(t *testing.T) {
	r := emitValidationRecipe()
	var a [128]int8
	a[0], a[1] = 1, 1
	for _, v := range []struct {
		ids []byte
		ok  bool
	}{
		{[]byte{129}, true}, {[]byte{1, 2}, true}, // either representation
		{nil, false}, {[]byte{0, 129}, false}, {[]byte{2, 1}, false},
		{[]byte{1, 1, 2}, false}, {[]byte{1, 129}, false}, {[]byte{130}, false},
		{[]byte{1, 3}, false}, // same support size, different column
	} {
		if validateEmit(a[:], 1, r, emitValidationRow(v.ids...)) != v.ok {
			t.Fatal(v)
		}
	}
	a[2] = 1
	if validateEmit(a[:], 1, r, emitValidationRow(131)) || !validateEmit(a[:], 1, r, emitValidationRow(3, 129)) {
		t.Fatal("invalid intermediate must stay invalid")
	}
	if validateEmit(a[:], 1, &arbor.Recipe{}, emitValidationRow(3, 129)) {
		t.Fatal("undefined slot")
	}
	// Check all columns, all four alignments and both flip orientations.
	for off := range 4 {
		raw := make([]int8, 128+off)[off:]
		for j := range 128 {
			for _, flip := range []bool{false, true} {
				var q arbor.Recipe
				if flip {
					q[2+j/8] = 1 << uint(j%8)
				}
				raw[j] = 1
				packet := emitValidationRow(byte(j + 1))
				if flip {
					packet = emitValidationRow()
				}
				if !validateEmit(raw, 1, &q, packet) {
					t.Fatal("bit", off, j, flip)
				}
				for _, x := range []int8{-128, -1, 0, 2, 127} {
					raw[j] = x
					if validateEmit(raw, 1, &q, packet) {
						t.Fatal("bad value", off, j, flip, x)
					}
				}
				raw[j] = 0
			}
		}
		// A malformed value can pack to exactly the expected 128 bits.
		raw[0], raw[4] = 2, 1
		if validateEmit(raw, 1, &arbor.Recipe{}, emitValidationRow(5)) {
			t.Fatal("hidden nonbinary input", off)
		}
	}
}

func TestValidateEmitOverwrite(t *testing.T) {
	r := emitValidationRecipe()
	a := make([]int8, 3*128)
	a[0] = 1
	a[128], a[129] = 1, 1
	a[258], a[259] = 1, 1
	// Read slot 1, replace it by 1+2, then replace it again by 3+4.
	p := []byte{3, 0, 0, 1, 1, 0, 0, 0, 1, 1, 1, 1, 2, 1, 1, 0, 1, 0, 1, 1, 1, 3, 4, 1, 1, 0, 2, 0, 1}
	if !validateEmit(a, 3, r, p) {
		t.Fatal("overwrite after last use")
	}
	for i := range len(p) {
		if validateEmit(a, 3, r, p[:i]) {
			t.Fatal("truncated", i)
		}
	}
	bad := func(q []byte) {
		t.Helper()
		if validateEmit(a, 3, r, q) {
			t.Fatal("accepted", q)
		}
	}
	bad(append(slices.Clone(p), 0))
	for i, v := range map[int]byte{
		0: 0, 1: 2, 3: 0, 4: 129, 5: 255, 6: 3, 7: 1, 8: 0, 9: 255, 10: 0, 11: 0, 12: 1, 13: 0,
		16: 0, 18: 2, 21: 1, 22: 3, 23: 0, 26: 1, 28: 4,
	} {
		q := slices.Clone(p)
		q[i] = v
		bad(q)
	}
	if validateEmit(a, 3, &arbor.Recipe{}, p) {
		t.Fatal("extension without 127 old sums")
	}
	// Overwrite the second input, including an unused invalid old slot.
	joined := func(x, y, z, id byte) []byte { return []byte{1, 0, 1, 1, x, y, z, 1, 0, 0, 0, id} }
	if !validateEmit(a[128:256], 1, r, joined(1, 2, 2, 2)) {
		t.Fatal("z==y")
	}
	if !validateEmit(a[128:256], 1, r, joined(1, 2, 130, 130)) {
		t.Fatal("replace poison")
	}
	if !validateEmit(a[:128], 1, r, joined(1, 129, 5, 1)) || validateEmit(a[128:256], 1, r, joined(1, 129, 5, 5)) {
		t.Fatal("unused overlap or use of a double-counted column")
	}
	// A bad first operand must not behave like the empty set. Its
	// second operand (slot 132) on its own would match columns 3,4.
	left := make([]int8, 128)
	left[3], left[4] = 1, 1
	if !validateEmit(left, 1, r, emitValidationRow(132)) || validateEmit(left, 1, r, joined(130, 132, 130, 130)) {
		t.Fatal("invalid first operand")
	}
	// Even an unused instruction must not use a replaced old endpoint.
	if validateEmit(a[:128], 1, r, []byte{1, 0, 2, 1, 2, 3, 2, 2, 5, 4, 1, 0, 0, 0, 1}) {
		t.Fatal("stale old input")
	}
	// A zero delta may only precede the first nonempty output.
	if validateEmit(a[:256], 2, r, []byte{2, 0, 0, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 1, 0, 129}) {
		t.Fatal("later zero delta")
	}
	// Both stages correctly describe the empty row but only row 0
	// is addressed. Counting rows alone would miss this.
	if validateEmit(make([]int8, 256), 2, r, []byte{2, 0, 0, 1, 0, 0, 0, 0, 1, 1, 1, 2, 1, 0, 0, 0, 0}) {
		t.Fatal("duplicate across stages")
	}
}

func TestValidateEmitShape(t *testing.T) {
	a := make([]int8, 128*2)
	r := &arbor.Recipe{}
	for _, x := range []struct {
		m int
		r *arbor.Recipe
	}{
		{-1, r}, {0, r}, {1, r}, {3, r}, {16385, r}, {int(^uint(0) >> 1), r},
		{2, nil}, {2, &arbor.Recipe{1}}, {2, &arbor.Recipe{1, 1, 19: 1}}, {2, &arbor.Recipe{19: 1}},
	} {
		if validateEmit(a, x.m, x.r, []byte{1, 0, 0, 1, 0, 1, 0, 0, 1, 0}) {
			t.Fatal(x)
		}
	}
	for _, p := range [][]byte{
		{1, 0, 0, 1, 0, 1, 0, 0, 0, 0},       // duplicate
		{1, 0, 0, 1, 0, 1, 1, 0, 0, 0},       // unordered
		{1, 0, 0, 2, 0, 0, 0, 0, 0, 0, 1, 0}, // early split
		{1, 0, 0, 1, 0, 0, 0, 0},             // missing row
	} {
		if validateEmit(a, 2, r, p) {
			t.Fatal(p)
		}
	}
	a[0] = 1
	if validateEmit(a, 2, r, []byte{1, 0, 0, 2, 1, 0, 0, 0, 1, 0, 0, 1, 0}) {
		t.Fatal("decreasing widths")
	}
	if !validateEmit(a, 2, r, []byte{1, 0, 0, 2, 0, 0, 1, 0, 1, 0, 0, 0, 1}) {
		t.Fatal("position resets on new width")
	}
}

func TestValidateEmitLimits(t *testing.T) {
	r := emitValidationRecipe()
	write := func(ds []int) []byte {
		p := binary.LittleEndian.AppendUint16(nil, uint16(len(ds)))
		for i, d := range ds {
			p = append(p, byte(d), 1)
			for range d {
				p = append(p, 1, 2, 255)
			}
			p = append(p, 0, 0, byte(i), byte(i>>8))
		}
		return p
	}
	valid := append([]int{0}, slices.Repeat([]int{1}, 256)...)
	for _, v := range []struct {
		ds []int
		ok bool
	}{
		{valid, true}, {append(slices.Clone(valid), 1), false},
		{[]int{254, 2}, true}, {[]int{255, 1}, false}, {[]int{254, 3}, false},
	} {
		if validateEmit(make([]int8, 128*len(v.ds)), len(v.ds), r, write(v.ds)) != v.ok {
			t.Fatal(v.ds)
		}
	}
	// All 129 possible widths and 63 extra full groups of empty
	// rows. Consecutive positions cross the 8-bit boundary.
	const m = 16384
	const zeros = m - 128
	a := make([]int8, m*128)
	p := []byte{1, 0, 0, 192}
	for i := 0; i < zeros; i += 256 {
		n := min(256, zeros-i)
		p = append(p, 0, byte(n-1))
		for j := range n {
			p = binary.LittleEndian.AppendUint16(p, uint16(i+j))
		}
	}
	for w := 1; w <= 128; w++ {
		pos := zeros + w - 1
		p = append(p, byte(w), 0, byte(pos), byte(pos>>8))
		for j := range w {
			p = append(p, byte(j+1))
			a[pos*128+j] = 1
		}
	}
	if !validateEmit(a, m, &arbor.Recipe{}, p) {
		t.Fatal("maximum rows")
	}
	// Exchange the last destination of group 0 and the first of
	// group 1. Each group remains sorted, the pair no longer is.
	p[516], p[517], p[520], p[521] = 0, 1, 255, 0
	if validateEmit(a, m, &arbor.Recipe{}, p) {
		t.Fatal("order across chunks")
	}
}

func TestValidateEmitAudit(t *testing.T) {
	if os.Getenv("FMATRIX_EMIT_AUDIT") != "1" {
		t.Skip("optional local emit fixtures")
	}
	read := func(path string) [][]string {
		f, e := os.Open("../../" + path)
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
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	roster := read("results/row-order/emit/cases.csv")
	cache := read("results/row-order/emit/plans.csv")
	if len(roster) != 42 || len(cache) != 378 {
		t.Fatal("roster")
	}
	type result struct{ rows, bytes, allocs int }
	var total [4]result
	for i, row := range roster {
		name := row[0]
		m, e := strconv.Atoi(row[1])
		if e != nil {
			t.Fatal(e)
		}
		f, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if e != nil || len(f) < at+arbor.Size*arbor.Choices || digest(f[64:end]) != row[7] || digest(f[at:at+arbor.Size*arbor.Choices]) != row[15] {
			t.Fatal(name, e)
		}
		a := make([]int8, m*128)
		for j := range a {
			a[j] = int8(f[64+j])
		}
		r := (*arbor.Recipe)(f[at+arbor.Center*arbor.Size:])
		initial := *r
		offset := at + 1104
		for j, method := range []string{"single", "fixed", "drop", "advance"} {
			nbytes := int(binary.LittleEndian.Uint32(f[at+1088+4*j:]))
			if nbytes < 2 || nbytes > len(f)-offset {
				t.Fatal("packet length", name, method)
			}
			p := f[offset : offset+nbytes]
			offset += nbytes
			c := cache[i*9+2*j]
			if c[0] != name || c[1] != method+"-a" || c[7] != row[1] || c[12] != digest(p) {
				t.Fatal("packet", name, method)
			}
			var ok bool
			n := testing.AllocsPerRun(1, func() { ok = validateEmit(a, m, r, p) })
			if !ok || initial != *r || digest(p) != c[12] {
				t.Fatal(name, method, n)
			}
			a[len(a)-1] ^= 1
			if validateEmit(a, m, r, p) {
				t.Fatal("last column", name, method)
			}
			a[len(a)-1] ^= 1
			if validateEmit(a, m, r, p[:len(p)-1]) {
				t.Fatal("last byte", name, method)
			}
			total[j].rows += m
			total[j].bytes += len(p)
			total[j].allocs += int(n)
		}
		for j, x := range a {
			if x != int8(f[64+j]) {
				t.Fatal("input modified", name, j)
			}
		}
	}
	t.Log(total)
}
