//go:build !armprobe && statefixtures

package indexpanel

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Run after tools/row_states.py --prepare. Only hashes and shape
// summaries are checked in. The UCI rows stay in the ignored build tree.
func TestStatePublicWire(t *testing.T) {
	src, err := os.Open("../../results/row-order/categorical/states/profiles.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	rows, err := csv.NewReader(src).ReadAll()
	if err != nil || len(rows) != 49 {
		t.Fatal("profiles", len(rows), err)
	}
	index := map[string]int{}
	for j, key := range rows[0] {
		index[key] = j
	}
	for _, r := range rows[1:] {
		name := r[index["case"]]
		m, _ := strconv.Atoi(r[index["m"]])
		k, _ := strconv.Atoi(r[index["k"]])
		raw, err := os.ReadFile(filepath.Join("../../build/row-groups-inputs", name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		for _, mode := range []struct {
			name string
			o    StateOptions
		}{
			{"natural3", StateOptions{Natural: true}}, {"three", StateOptions{}}, {"few", StateOptions{MaxTables: 8}},
		} {
			p, err := PackStates(a, m, k, mode.o)
			if err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprintf("%x", sha256.Sum256(p.data))
			if want := r[index[mode.name+"_sha256"]]; got != want {
				t.Fatal(name, mode.name, got, want)
			}
		}
	}
}
