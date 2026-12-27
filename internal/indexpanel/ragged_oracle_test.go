//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Check the best pre-fallback solution as well as the actual format.
// Python computes inner counts with bit planes and no rank or lag bounds.
func TestRaggedOracle(t *testing.T) {
	root := os.Getenv("FMATRIX_RAGGED_ROOT")
	if root == "" {
		t.Skip("optional cropped inputs")
	}
	f, err := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/ragged/profiles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 41 {
		t.Fatal("profiles", err)
	}
	col := map[string]int{}
	for i, key := range rows[0] {
		col[key] = i
	}
	for _, r := range rows[1:] {
		val := func(key string) int {
			idx, ok := col[key]
			if !ok {
				t.Fatal(key)
			}
			n, err := strconv.Atoi(r[idx])
			if err != nil {
				t.Fatal(key, err)
			}
			return n
		}
		m, k := val("m"), val("k")
		data, err := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", r[0]+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(data[64+i])
		}
		for i, key := range []string{"ragged", "ragged-work"} {
			mode, price := AxisMode(1+i), 3+8*i
			s, _, err := axisInput(x, m, k, price)
			if err != nil {
				t.Fatal(err)
			}
			best := newRagged(s).solveAll(1<<28, true)
			want := axisChoice{val(key + "_score"), val(key + "_proposal_writes"), val(key + "_proposal_span")}
			if best != want {
				t.Fatal(r[0], key, "proposal", best, want)
			}
			p, err := PackRagged(x, m, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			if p.Bytes() != val(key+"_left") || 4*p.WorkLen4() != val(key+"_work") ||
				p.Span() != val(key+"_span") || p.Corrections() != val(key+"_corrected") {
				t.Fatal(r[0], key, p.Bytes(), 4*p.WorkLen4(), p.Span(), p.Corrections())
			}
			expectColumnProduct(t, p, m, k, p.data, x)
		}
	}
	t.Log("40 inputs, 80 proposals and actual plans")
}
