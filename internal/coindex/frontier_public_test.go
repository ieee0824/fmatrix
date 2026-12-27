package coindex

import (
	"encoding/csv"
	"os"
	"slices"
	"strconv"
	"testing"
)

func TestFrontierPublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_FRONTIER_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_frontier_arm.py --go after preparing the public panels")
	}
	publicProjectionAudit(t, dest, "frontier")
}

func TestParentPublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_PARENTS_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_parents_arm.py --go after preparing the public panels")
	}
	publicProjectionAudit(t, dest, "parents")
}

func TestWarmPublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_WARM_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_warm_arm.py --go after preparing the public panels")
	}
	publicProjectionAudit(t, dest, "warm")
}

func TestEndpointsPublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_ENDPOINTS_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_paid_prefix.py --go after preparing the public panels")
	}
	publicProjectionAudit(t, dest, "endpoints")
}

func TestBucketsPublic(t *testing.T) {
	dest := os.Getenv("FMATRIX_BUCKETS_AUDIT")
	if dest == "" {
		t.Skip("run tools/row_buckets_arm.py --go after preparing the public panels")
	}
	publicProjectionAudit(t, dest, "buckets")
}

func publicProjectionAudit(t *testing.T, dest, family string) {
	t.Helper()
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	write := func(r ...string) {
		if err := w.Write(r); err != nil {
			t.Fatal(err)
		}
	}
	num := func(v string) int {
		i, e := strconv.Atoi(v)
		if e != nil {
			t.Fatal(e)
		}
		return i
	}
	it := strconv.Itoa
	u := func(v uint64) string { return strconv.FormatUint(v, 10) }
	if family == "buckets" {
		write("case", "method", "m", "n", "split", "moved", "ones", "twos", "threes", "adds", "rejected", "subset", "equal")
	} else if family == "endpoints" {
		write("case", "query", "mask", "rows", "q")
	} else if family == "warm" {
		write("case", "method", "m", "n", "candidates", "queries", "raw_rows", "hashed", "skipped", "built", "extensions")
	} else if family == "parents" {
		write("case", "method", "m", "n", "candidates", "queries", "raw_rows", "hashed", "skipped")
	} else {
		write("case", "method", "m", "n", "single_rows", "pair_rows", "passes", "queries", "accepted", "derived", "raw_rows", "reprojected", "extension_checks")
	}
	digest := make(map[string]string)
	for _, r := range panelRecords(t, "corpus128/cases.csv") {
		digest[r["case"]] = r["inputs"]
	}
	table := make(map[string][]uint16)
	for _, r := range panelRecords(t, "widekeys/plans.csv") {
		if r["cap"] != "16" || r["mode"] != "ops" {
			continue
		}
		a := make([]uint16, 1<<num(r["n"]))
		for i := range a {
			a[i] = 257
		}
		a[0] = 1
		table[r["case"]] = a
	}
	for _, r := range panelRecords(t, "widekeys/keys.csv") {
		a := table[r["case"]]
		id := num(r["mask"])
		if id == 0 || a[id] != 257 {
			t.Fatal("duplicate")
		}
		a[id] = uint16(num(r["q"]))
	}
	count := 0
	for _, r := range panelRecords(t, "widekeys/plans.csv") {
		if r["cap"] != "16" || r["mode"] != "ops" {
			continue
		}
		name := r["case"]
		m, n := num(r["m"]), num(r["n"])
		rows, _ := panelBytes(t, name, digest[name], m, n)
		got := checkFrontier(t, rows, n, table[name])
		if family == "endpoints" {
			var s witnessSearch
			s.start(rows, n, 16, Operations)
			s.small()
			s.walk(nil, func(part int) {
				from := s.log.RawRows
				s.directWords(part)
				write(name, it(s.log.Queries), it(part), u(s.log.RawRows-from), it(int(s.cells[part])))
			})
			if !slices.Equal(s.cells, table[name]) || s.log != got[0] {
				t.Fatal("endpoint support", name)
			}
			count++
			continue
		}
		if family != "frontier" {
			var base frontier
			base.start(rows, n, 16, Operations)
			base.explore(false)
			want, stats, _ := base.partition()
			if family == "buckets" {
				data := checkBuckets(t, rows, n, table[name])
				for mode, key := range []string{"z1", "z3", "cut1", "cut3", "ord3"} {
					p, z, ok := SolveBuckets(rows, n, Operations, BucketRule(mode))
					x := data[mode]
					x.States, x.Edges = stats.States, stats.Edges
					if !ok || p != want || z != x {
						t.Fatal("buckets optimum", name, key)
					}
					write(name, key, it(m), it(n), u(z.Split), u(z.Moved), u(z.Emitted[1]), u(z.Emitted[2]), u(z.Emitted[3]), u(z.Transforms), it(z.Rejected), it(z.BySubset), it(z.ByEquality))
				}
				count++
				continue
			}
			if family == "warm" {
				labels := []string{"plain", "two", "all32", "top32", "all64", "top64", "mean32", "mean64"}
				for mode, key := range labels {
					var s warmSearch
					s.start(rows, n, 16, Operations)
					s.exploreWarm(WarmRule(mode))
					if !slices.Equal(s.cells, table[name]) || s.log != got[0] {
						t.Fatal("warm support", name, key)
					}
					p, z, ok := s.partition()
					if !ok || p != want || z != stats {
						t.Fatal("warm optimum", name, key)
					}
					write(name, key, it(m), it(n), u(s.candidates), it(z.Queries), u(z.RawRows), u(s.hashed), u(z.RawRows-s.hashed), it(len(s.parents)), it(s.extensions))
				}
				count++
				continue
			}
			for mode, key := range []string{"plain", "prev", "one", "two"} {
				var s witnessSearch
				s.start(rows, n, 16, Operations)
				s.exploreWitnesses(ParentRule(mode))
				if !slices.Equal(s.cells, table[name]) || s.log != got[0] {
					t.Fatal("parent support", name, key)
				}
				p, z, ok := s.partition()
				if !ok || p != want || z != stats {
					t.Fatal("parent optimum", name, key)
				}
				write(name, key, it(m), it(n), u(s.candidates), it(z.Queries), u(z.RawRows), u(s.hashed), u(z.RawRows-s.hashed))
			}
			count++
			continue
		}
		for i, mode := range []string{"near", "batch"} {
			z := got[i]
			write(name, mode, it(m), it(n), u(z.SingleRows), u(z.PairRows), it(z.Passes), it(z.Queries), it(z.Accepted), it(z.Derived), u(z.RawRows), u(z.Reprojected), u(z.ExtensionChecks))
		}
		count++
	}
	if count != 14 {
		t.Fatal("panel count")
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
}
