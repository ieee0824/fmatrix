package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"fmatrix/internal/arbor"
)

func TestReedAudit(t *testing.T) {
	if os.Getenv("FMATRIX_REED_AUDIT") != "1" {
		t.Skip("optional local ribbon fixtures")
	}
	load := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/ribbon/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		v, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return v[1:]
	}
	num := func(x string) int {
		n, e := strconv.Atoi(x)
		if e != nil {
			t.Fatal(e)
		}
		return n
	}
	digest := func(v []byte) string { return fmt.Sprintf("%x", sha256.Sum256(v)) }
	cases, plans := load("cases"), load("plans")
	if len(cases) != 42 || len(plans) != 8*len(cases) {
		t.Fatal("fixture count")
	}
	type totals struct {
		cases, rows, plain, reserved, moved, encoded, greedy, cross         int
		scan, greedyScan, crossScan, faster, equal, same, allocs, oldAllocs int
	}
	all := make(map[string]totals)
	for i, row := range cases {
		name, m, hint := row[0], num(row[1]), num(row[17])
		raw, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(raw) < at+arbor.Size*arbor.Choices || digest(raw[64:end]) != row[7] ||
			digest(raw[end:end+16*m]) != row[8] || digest(raw[at:at+arbor.Size*arbor.Choices]) != row[15] ||
			hint != int(binary.LittleEndian.Uint32(raw[at:])) {
			t.Fatal("fixture", name, err)
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		for j := range b {
			b[j] = int8(raw[end-512+j])
		}
		r := (*arbor.Recipe)(raw[at+arbor.Center*arbor.Size:])
		want, terms, scan := reedReference(t, a, m, r)
		if terms != hint || !want.signed {
			t.Fatal("fixture shape", name)
		}
		reserve := m + hint
		if r.Count() != 0 || hint < 128 {
			reserve = min(reserve, 4*hint+2*((m+31)/32))
		}
		// Force the bounded first pass alone. In particular, an empty
		// run must fit in two bytes without reserving 32 plain headers.
		var block sproutBlock
		lo, tail, u, ok := block.reedWrite(a, m, r, make([]byte, reserve), true)
		if !ok || lo < 0 || u != hint || lo+tail+want.start != want.Bytes() {
			t.Fatal("unexpected restart", name, lo, tail, u, hint)
		}
		moved := 0
		if lo+tail < reserve {
			moved = tail
		}
		var p, old *Ribbon
		allocs := testing.AllocsPerRun(1, func() { p, err = PackReed(a, m, 128, r, hint) })
		if err != nil || !bytes.Equal(p.data, want.data) || cap(p.data) != p.start+reserve {
			t.Fatal("blocked greedy", name, err)
		}
		oldAllocs := testing.AllocsPerRun(1, func() { old, err = PackRibbon(a, m, 128, RibbonGreedy, r, hint) })
		greedy := plans[8*i+int(RibbonGreedy)]
		cross := plans[8*i+int(RibbonCross)]
		if err != nil || greedy[0] != name || cross[0] != name || greedy[1] != "greedy" || cross[1] != "cross" ||
			digest(old.data) != greedy[3] || scan < num(cross[4]) {
			t.Fatal("control", name, err)
		}
		dst := make([]int32, 4*m)
		if err = p.Mul4(dst, b, make([]uint32, p.WorkLen4())); err != nil {
			t.Fatal(name, err)
		}
		for j, v := range dst {
			if v != int32(binary.LittleEndian.Uint32(raw[end+4*j:])) {
				t.Fatal("output", name, j)
			}
		}
		band := row[9]
		if strings.HasPrefix(band, "piece") {
			band = "piece"
		} else if band != "public" && band != "columns" {
			band = "held"
		}
		for _, key := range []string{band, "all"} {
			s := all[key]
			s.cases++
			s.rows += m
			s.plain += p.start + m + hint
			s.reserved += cap(p.data)
			s.moved += moved
			s.encoded += p.Bytes()
			s.greedy += old.Bytes()
			s.cross += num(cross[2])
			s.scan += scan
			s.greedyScan += num(greedy[4])
			s.crossScan += num(cross[4])
			if scan < num(greedy[4]) {
				s.faster++
			} else if scan == num(greedy[4]) {
				s.equal++
			}
			if bytes.Equal(old.data, p.data) {
				s.same++
			}
			s.allocs += int(allocs)
			s.oldAllocs += int(oldAllocs)
			all[key] = s
		}
	}
	for _, band := range []string{"public", "columns", "piece", "held", "all"} {
		t.Logf("%s %+v", band, all[band])
	}
}
