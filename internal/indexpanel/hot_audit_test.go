//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestHotAudit(t *testing.T) {
	if os.Getenv("FMATRIX_HOT_AUDIT") != "1" {
		t.Skip("requires hot fixtures and Counter plans")
	}
	plans := map[string]map[string]string{}
	for _, v := range panelRecords(t, "hot", "plans") {
		plans[v["case"]+"/"+v["method"]] = v
	}
	cases := panelRecords(t, "hot", "cases")
	if len(cases) != 26 || len(plans) != 104 {
		t.Fatal("coverage")
	}
	matched := 0
	for _, r := range cases {
		c := r["case"]
		m, err := strconv.Atoi(r["m"])
		if err != nil || m <= 0 || m > 16384 {
			t.Fatal(c, m)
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
		live := liveHotColumns(a, m)
		for i, limit := range []int{1, 4, 0} {
			mode := [...]string{"once", "four", "proof"}[i]
			key := c + "/" + mode
			p, plan, err := PackHot(a, m, 128, limit)
			if err != nil {
				t.Fatal(key, err)
			}
			rec := plans[key]
			check := func(k string, x int) {
				if strconv.Itoa(x) != rec[k] {
					t.Fatalf("%s: %s %d != %s", key, k, x, rec[k])
				}
			}
			check("groups", plan.Count)
			check("fee", plan.Fee)
			check("lower", plan.Lower)
			check("rounds", plan.Rounds)
			check("evaluated", plan.Evaluated)
			var group [128]int
			var plus, minus [16]int
			for j, part := range plan.Parts[:plan.Count] {
				for _, column := range live[part.Start:part.End] {
					group[column] = j
				}
			}
			if len(p.fix) != 0 {
				for i, evt := range p.fix[1:] {
					j := group[evt&127]
					if i < int(p.fix[0]) {
						plus[j]++
					} else {
						minus[j]++
					}
				}
			}
			for j, part := range plan.Parts[:plan.Count] {
				for k, x := range map[string]int{"start": part.Start, "end": part.End, "q": part.Q,
					"support": plan.Support[j], "positive": plus[j], "negative": minus[j]} {
					want := strings.Fields(rec[k])
					if len(want) != plan.Count || want[j] != strconv.Itoa(x) {
						t.Fatal(key, j, k, x, want)
					}
				}
				if plus[j]+minus[j] != plan.Errors[j] {
					t.Fatal(key, "repairs")
				}
			}
			out := make([]int32, m*4)
			if err := p.Mul4(out, b, make([]uint32, p.WorkLen4())); err != nil {
				t.Fatal(key, err)
			}
			for j, x := range out {
				if uint32(x) != binary.LittleEndian.Uint32(frame[end+4*j:]) {
					t.Fatal(key, j, x)
				}
			}
			matched += len(out)
		}
	}
	t.Log("checked", 3*len(cases), "plans and", matched, "output components")
}

func liveHotColumns(a []int8, m int) []int {
	var ids []int
	for j := range 128 {
		for i := range m {
			if a[i*128+j] != 0 {
				ids = append(ids, j)
				break
			}
		}
	}
	if len(ids) == 0 {
		return []int{0}
	}
	return ids
}
