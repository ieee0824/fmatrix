//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func TestPathAudit(t *testing.T) {
	if os.Getenv("FMATRIX_PATH_AUDIT") != "1" {
		t.Skip("requires the 37 tags fixtures")
	}
	plans := map[string]map[string]string{}
	for _, v := range panelRecords(t, "tags", "plans") {
		plans[v["case"]] = v
	}
	cases := panelRecords(t, "tags", "cases")
	if len(cases) != 37 || len(plans) != 37 {
		t.Fatal("coverage")
	}
	passed, one, limit, overflow, matched := 0, 0, 0, 0, 0
	for _, r := range cases {
		c := r["case"]
		m, err := strconv.Atoi(r["m"])
		if err != nil || m <= 0 || m > 65536 {
			t.Fatal(c)
		}
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		end := 576 + 128*m
		if err != nil || len(frame) < end+16*m || fmt.Sprintf("%x", sha256.Sum256(frame[64:end])) != r["inputs"] ||
			fmt.Sprintf("%x", sha256.Sum256(frame[end:end+16*m])) != r["answer"] {
			t.Fatal(c, err)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(frame[64+i])
		}
		for i := range b {
			b[i] = int8(frame[end-512+i])
		}
		p, count, err := PackPathTags(a, m, 128, 1, DuoEarly)
		if err != nil {
			t.Fatal(c, err)
		}
		rec := plans[c]
		q, err := strconv.Atoi(rec["tags"])
		if err != nil || (q > 256) != (count == -1) {
			t.Fatal("labels", c, q, count)
		}
		if (rec["hit"] == "1") != (count == 0) {
			t.Fatal("exact", c, count)
		}
		if r["band"] == "flip" && count != 1 {
			t.Fatal("one extra bit", c, count)
		}
		if p == nil {
			switch {
			case count == -1:
				overflow++
			case count > 1:
				limit++
			default:
				t.Fatal("rejection", c, count)
			}
			continue
		}
		passed++
		if count == 0 {
			if anchorDigest(t, &p.base.cuts, rec) != rec["first"] {
				t.Fatal("canonical prototype", c)
			}
		} else {
			one++
			t.Log(c, "adds", p.fix[0], "row", p.fix[1]>>8, "column", p.fix[1]&127)
		}
		d := make([]int32, m*4)
		if err := p.Mul4(d, b, make([]uint32, p.WorkLen4())); err != nil {
			t.Fatal(c, err)
		}
		for i, x := range d {
			if x != int32(binary.LittleEndian.Uint32(frame[end+4*i:])) {
				t.Fatal("product", c, i)
			}
		}
		matched += len(d)
	}
	if passed-one != 15 || one < 6 || passed+overflow+limit != 37 {
		t.Fatal("decision")
	}
	t.Log("returned", passed, "with one", one, "over budget", limit, "over alphabet", overflow, "checked", matched)
}
