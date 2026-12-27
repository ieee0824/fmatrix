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

	"fmatrix/internal/coindex"
)

type intervalAudit struct {
	name  string
	rule  A32Rule
	limit int
}

func TestHotAudit(t *testing.T) {
	if os.Getenv("FMATRIX_HOT_AUDIT") != "1" {
		t.Skip("requires hot fixtures and Counter plans")
	}
	auditIntervals(t, "hot", 26, 104, []intervalAudit{{"once", 0, 1}, {"four", 0, 4}, {"proof", 0, 0}})
}

func TestA32Audit(t *testing.T) {
	if os.Getenv("FMATRIX_A32_AUDIT") != "1" {
		t.Skip("requires a32 fixtures and Counter plans")
	}
	auditIntervals(t, "a32", 36, 288, []intervalAudit{
		{"clean", A32Clean, 0}, {"ham-one", A32Hamming, 1}, {"ham-all", A32Hamming, 0},
		{"sign-one", A32Signed, 1}, {"sign-all", A32Signed, 0},
	})
}

func auditIntervals(t *testing.T, family string, n, entries int, modes []intervalAudit) {
	t.Helper()
	plans := map[string]map[string]string{}
	for _, v := range panelRecords(t, family, "plans") {
		plans[v["case"]+"/"+v["method"]] = v
	}
	cases := panelRecords(t, family, "cases")
	if len(cases) != n || len(plans) != entries {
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
		for _, mode := range modes {
			key := c + "/" + mode.name
			var p *VotePlan
			var plan coindex.HotPlan
			if family == "a32" {
				var priced coindex.A32Plan
				p, priced, err = PackA32(a, m, 128, mode.limit, mode.rule)
				plan = coindex.HotPlan{SuffixPlan: priced.SuffixPlan, Support: priced.Support, Errors: priced.Repair, Lower: priced.Lower, Rounds: priced.Rounds, Evaluated: priced.Evaluated}
			} else {
				p, plan, err = PackHot(a, m, 128, mode.limit)
			}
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
				charge := plus[j] + minus[j]
				if family == "a32" {
					charge = 13*plus[j] + 17*minus[j]
				}
				if charge != plan.Errors[j] {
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
	t.Log("checked", len(modes)*len(cases), "plans and", matched, "output components")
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
