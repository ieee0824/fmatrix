//go:build chainbench

package blockdot

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// On-demand offline replay. The CSV contains counts, no host timing or
// input values. Follow docs/ROW_ROUTE.md to materialize the PMM1 files.
func TestRowRouteStudy(t *testing.T) {
	mode := os.Getenv("FMATRIX_ROWROUTE")
	if mode == "" {
		t.Skip("set FMATRIX_ROWROUTE=check or write to replay signed PMM1 files")
	}
	if mode != "check" && mode != "write" {
		t.Fatal("invalid replay option")
	}
	const root = "../.."
	f, err := os.Open(filepath.Join(root, "results", "chain-factors", "controls.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	table, err := csv.NewReader(f).ReadAll()
	if err != nil || len(table) != 83 {
		t.Fatal(err, len(table))
	}
	var out bytes.Buffer
	writer := csv.NewWriter(&out)
	_ = writer.Write([]string{"suite", "case", "m", "k", "method", "radius", "retained_B", "payload_B", "metadata_B", "work_B", "pairs", "short", "long", "wide", "links", "restore_adds", "flipped", "up", "down", "trees", "min_tree_payload_B", "min_tree_pairs", "candidates", "checksum"})
	for _, r := range table[1:] {
		m, e1 := strconv.Atoi(r[2])
		k, e2 := strconv.Atoi(r[3])
		if e1 != nil || e2 != nil || r[4] != "4" || filepath.Base(r[1]) != r[1] {
			t.Fatal("bad fixture", r[1])
		}
		pm, err := os.ReadFile(filepath.Join(root, "build", "factor-inputs", r[1]+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		pad := func(n int) int { return (n + 31) &^ 31 }
		b0 := 64 + pad(m*k)
		c0 := b0 + pad(k*4)
		if len(pm) != c0+pad(16*m) {
			t.Fatal("fixture shape", r[1])
		}
		for i, x := range []int{0x314d4d50, len(pm), 1, 0, 0, 0, 0, 0, len(pm) - 32, m, k, 4, 0} {
			if int(binary.LittleEndian.Uint32(pm[4*i:])) != x {
				t.Fatal("fixture header", r[1])
			}
		}
		a, b, want := make([]int8, m*k), make([]int8, 4*k), make([]int32, 4*m)
		state := sha256.New()
		state.Write(pm[64 : 64+len(a)])
		state.Write(pm[b0 : b0+len(b)])
		if fmt.Sprintf("%x", state.Sum(nil)) != r[6] || fmt.Sprintf("%x", sha256.Sum256(pm[c0:c0+16*m])) != r[7] {
			t.Fatal("input digest", r[1])
		}
		for i := range a {
			a[i] = int8(pm[64+i])
		}
		for i := range b {
			b[i] = int8(pm[b0+i])
		}
		for i := range want {
			want[i] = int32(binary.LittleEndian.Uint32(pm[c0+4*i:]))
		}
		prices := [6]int{}
		visits := [6]int{}
		var stats [6]RowRouteStats
		for objective, label := range []string{"bytes", "hamming", "star", "local", "compact", "compact-hamming"} {
			radius := 4
			if objective == RowRouteStar {
				radius = 0
			}
			var q *RowRoute4
			var run func([]int32, []int8, []uint32) error
			if objective < 4 {
				plan, err := PackRowRoute4(a, m, k, radius, objective)
				if err != nil {
					t.Fatal(r[1], label, err)
				}
				q, run = plan, plan.Mul4
			} else {
				plan, err := PackCompactRoute4(a, m, k, radius, objective-4)
				if err != nil {
					t.Fatal(r[1], label, err)
				}
				q, run = &plan.q, plan.Mul4
				rebased := make([]int32, 4*m)
				for i, x := range want {
					rebased[i] = ^x
				}
				if err := plan.MulRebased4(rebased, b); err != nil || !slices.Equal(rebased, want) {
					t.Fatal(r[1], label, "rebase", err)
				}
				if k > 8192 {
					runs, ops := rebaseCost(plan)
					t.Logf("%s %s rebase runs=%d additions+subtractions=%d", r[1], label, runs, ops)
				}
			}
			dst := make([]int32, len(want))
			for i, v := range want {
				dst[i] = ^v
			}
			if err := run(dst, b, make([]uint32, q.WorkLen4())); err != nil || !slices.Equal(want, dst) {
				t.Fatal(r[1], label, err)
			}
			p := q.Stats()
			stats[objective] = p
			prices[objective], visits[objective] = q.Bytes(), p.Pairs
			item := append([]string{}, r[:4]...)
			item = append(item, label)
			for _, v := range []int{radius, q.Bytes(), 4 * len(q.data), 4 * (len(q.desc) + len(q.order)),
				4 * q.WorkLen4(), p.Pairs, p.Short, p.Long, p.Wide, p.Links, 4 * (p.Links + (p.Up+p.Down+p.Trees-1)*m),
				p.Flipped, p.Up, p.Down, p.Trees, 4 * p.TreeWords, p.TreePairs, p.Candidates} {
				item = append(item, strconv.Itoa(v))
			}
			item = append(item, strconv.FormatUint(uint64(q.Checksum()), 10))
			_ = writer.Write(item)
		}
		for _, base := range []int{0, 1} {
			if prices[4+base] != 4*(stats[base].TreeWords+m*((k+8191)/8192)) ||
				visits[4+base] != stats[base].TreePairs ||
				prices[4+base] > prices[base] {
				t.Fatal(r[1], "tree accounting", stats[base], stats[base+4], prices)
			}
		}
		if prices[0] != slices.Min(prices[:4]) || prices[3] > prices[2] || prices[4] != slices.Min(prices[:]) || visits[1] != slices.Min(visits[:]) || visits[5] != visits[1] {
			t.Fatal(r[1], prices, visits)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "results", "rowroute", "summary.csv")
	if mode == "write" {
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, out.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	} else if old, err := os.ReadFile(name); err != nil || !bytes.Equal(old, out.Bytes()) {
		t.Fatal("stale row route study", err)
	}
}
