package coindex

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func panelRecords(t *testing.T, f string) []map[string]string {
	t.Helper()
	root := filepath.Join("..", "..")
	src, err := os.Open(filepath.Join(root, "results", "row-order", f))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	rows, err := csv.NewReader(src).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, r := range rows[1:] {
		v := map[string]string{}
		for i, k := range rows[0] {
			v[k] = r[i]
		}
		out = append(out, v)
	}
	return out
}

func panelBytes(t *testing.T, name, digest string, m, n int) ([]byte, []int) {
	t.Helper()
	root := filepath.Join("..", "..")
	blob, e := os.ReadFile(filepath.Join(root, "build", "row-groups-inputs", name+".pmm1"))
	if e != nil {
		t.Fatal(e)
	}
	if len(blob) < 64+128*m+512 {
		t.Fatal("short fixture", name)
	}
	sum := sha256.Sum256(blob[64 : 64+128*m+512])
	if digest != hex.EncodeToString(sum[:]) {
		t.Fatal("changed fixture", name)
	}
	var groups []int
	left := blob[64 : 64+m*128]
	for j := range 16 {
		for i := range m {
			at := 128*i + 8*j
			if slices.Contains(left[at:at+8], byte(1)) {
				groups = append(groups, j)
				break
			}
		}
	}
	if len(groups) != n {
		t.Fatal("changed columns", name)
	}
	rows := make([]byte, m*n)
	for i := range m {
		for j, k := range groups {
			at := 128*i + 8*k
			for bit, v := range left[at : at+8] {
				rows[n*i+j] |= v << bit
			}
		}
	}
	return rows, groups
}

func TestWidePublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_WIDE_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_widekeys.py --go with the local public panels")
	}
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	write := func(row ...string) {
		if e := writer.Write(row); e != nil {
			t.Fatal(e)
		}
	}
	write("case", "mode", "cap", "probed", "admitted", "visited", "rewound", "states", "edges", "rank_B", "cells_B", "scores_B", "inherit_visited", "inherit_checked", "inherit_rewound", "inherit_rank_B")
	it := strconv.Itoa
	num := func(v string) int {
		x, e := strconv.Atoi(v)
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	digest := map[string]string{}
	for _, r := range panelRecords(t, "corpus128/cases.csv") {
		digest[r["case"]] = r["inputs"]
	}
	plans := panelRecords(t, "widekeys/plans.csv")
	if len(plans) != 84 {
		t.Fatal("expected 84 public partitions")
	}
	for _, r := range plans {
		name, m, n, limit := r["case"], num(r["m"]), num(r["n"]), num(r["cap"])
		rows, groups := panelBytes(t, name, digest[name], m, n)
		obj := Operations
		if r["mode"] == "space" {
			obj = Storage
		}
		plan, st, ok := SolveWide(rows, n, limit, obj)
		if !ok || st.Visited-st.Rewound != uint64(st.Probed-st.Admitted) {
			t.Fatal(name, "rewind")
		}
		alt, sp, checks, good := SolveWideSplit(rows, n, limit, obj)
		if !good || plan != alt || sp.Admitted != st.Admitted || sp.Probed != st.Probed ||
			sp.Visited > st.Visited || sp.Rewound > checks || checks > sp.Visited || sp.RankBytes != m+255 ||
			sp.States != st.States || sp.Edges != st.Edges {
			t.Fatal("different label inheritance", name, st, sp, alt, plan)
		}
		var chunks, coeffs []string
		for _, part := range plan.Parts[:plan.Count] {
			var ids []string
			for j, k := range groups {
				if part.Mask>>j&1 != 0 {
					ids = append(ids, it(k))
				}
			}
			chunks = append(chunks, strings.Join(ids, "+"))
			coeffs = append(coeffs, it(int(part.Q)))
		}
		if strings.Join(chunks, " ") != r["cover"] || strings.Join(coeffs, " ") != r["sizes"] {
			t.Fatal("cover", name, obj, limit, chunks, coeffs, r["cover"], r["sizes"])
		}
		write(name, r["mode"], it(limit), it(st.Probed), it(st.Admitted), strconv.FormatUint(st.Visited, 10),
			strconv.FormatUint(st.Rewound, 10), it(st.States), it(st.Edges), it(st.RankBytes), it(st.CellsBytes), it(st.ScoresBytes),
			strconv.FormatUint(sp.Visited, 10), strconv.FormatUint(checks, 10), strconv.FormatUint(sp.Rewound, 10), it(sp.RankBytes))
	}
	writer.Flush()
	if e := writer.Error(); e != nil {
		t.Fatal(e)
	}
}
