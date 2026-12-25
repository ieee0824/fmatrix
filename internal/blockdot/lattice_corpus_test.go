//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func checkLatticePacking(t *testing.T, name string, a []int8, m, k int) {
	t.Helper()
	for _, sorted := range []bool{false, true} {
		var want *Cut4
		if sorted {
			want = TryOrderedCut4(a, m, k, true)
		} else {
			want = TryCut4(a, m, k, 256, true)
		}
		got := TryLatticeCut4(a, m, k, sorted)
		if want == nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("%s: different cut plan, sorted=%t", name, sorted)
		}
	}
	for rule := Share256; rule <= ShareOrderedTraffic; rule++ {
		want := TryShare4(a, m, k, rule)
		got := TryLatticeShare4(a, m, k, rule)
		if want == nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("%s: different shared plan %d", name, rule)
		}
	}
}

func TestLatticePacking(t *testing.T) {
	for _, k := range []int{1, 4, 9, 255, 256, 257, 511, 512, 513, 775, 1280} {
		const m = 17
		a := make([]int8, m*k)
		checkLatticePacking(t, "empty", a, m, k)
		for j := range k {
			for i := range m {
				if (i+j/37)%7 == 0 {
					continue
				}
				a[i*k+j] = int8([]int{-128, 127, -11, 42, 1}[(i+j/128)%5])
			}
		}
		checkLatticePacking(t, "runs", a, m, k)
		for _, r := range []ShareRule{ShareDirect, Share64, ShareAfter, ShareOrderedTraffic + 1} {
			if TryLatticeShare4(a, m, k, r) != nil {
				t.Fatal("unsupported rule accepted", r)
			}
		}
		if TryLatticeCut4(a[1:], m, k, false) != nil || TryLatticeCut4(a[1:], m, k, true) != nil ||
			TryLatticeShare4(a[1:], m, k, Share256) != nil {
			t.Fatal("short matrix")
		}
	}
}

// Inputs are verified by the Python driver. Rebuild all twelve plans
// from scratch, comparing the actual packed arrays, including their order.
func TestLatticeArchive(t *testing.T) {
	manifest := os.Getenv("FMATRIX_LATTICE_MANIFEST")
	if manifest == "" {
		t.Skip("optional local PMM1 fixtures")
	}
	f, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := csv.NewReader(f).ReadAll()
	if err != nil || len(items) != 52 {
		t.Fatal(err, len(items))
	}
	seen := map[string]bool{}
	for _, line := range items[1:] {
		name := line[1]
		if name != filepath.Base(name) || seen[name] {
			t.Fatal("bad case")
		}
		seen[name] = true
		buf, err := os.ReadFile(filepath.Join("..", "..", "build", "factor-inputs", name+".pmm1"))
		if err != nil || len(buf) < 64 {
			t.Fatal(name, err)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(buf[i : i+4])) }
		m, k := word(36), word(40)
		if !panelShape(m, k) || k%4 != 0 || word(44) != 4 || word(4) != len(buf) || m > (len(buf)-64)/k {
			t.Fatal("size", name)
		}
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		checkLatticePacking(t, name, a, m, k)
		t.Log("verified", name)
	}
}
