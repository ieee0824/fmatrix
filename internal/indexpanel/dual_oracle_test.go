//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestDualArchive(t *testing.T) {
	root := os.Getenv("FMATRIX_DUAL_ROOT")
	if root == "" {
		t.Skip("optional dual corpus")
	}
	file, err := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/dual/profiles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil || len(rows) != 61 {
		t.Fatal(err, len(rows))
	}
	lookup := map[string]int{}
	for i, k := range rows[0] {
		lookup[k] = i
	}
	for _, row := range rows[1:] {
		number := func(name string) int {
			n, err := strconv.Atoi(row[lookup[name]])
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		data, err := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", row[0]+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		m, k := number("m"), number("k")
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(data[64+i])
		}
		checkGuardBytes(t, x, m, k)
		for _, inside := range []bool{false, true} {
			for _, mode := range []AxisMode{AxisMin, AxisWork} {
				label := "dual"
				unit := 9
				if inside {
					label += "-i"
					unit = 1
				}
				if mode == AxisWork {
					label += "-work"
				}
				p, err := packDual(x, m, k, mode, unit, false, GuardBoth)
				if err != nil || p.Span() != number(label+"_span") || p.Corrections() != number(label+"_corrected") || p.Bytes() != number(label+"_left") {
					t.Fatal(row[0], label, err)
				}
				if inside {
					z := p.Inside(true)
					if 4*z.WorkLen4() != number(label+"_work") {
						t.Fatal("inside work", row[0], label)
					}
					expectColumnProduct(t, z, m, k, p.data, x)
				} else {
					if 4*p.WorkLen4() != number(label+"_work") {
						t.Fatal("external work", row[0], label)
					}
					expectColumnProduct(t, p, m, k, p.data, x)
				}
			}
		}
	}
	t.Log("60 inputs, eight guard settings, four price profiles and exact corner products")
}
