//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"encoding/csv"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// The full corpus is generated locally, not tracked. Require every
// fixture and the predicted fallback decisions when explicitly requested.
func TestProjectionArchivedProposals(t *testing.T) {
	root := os.Getenv("FMATRIX_VERIFY_PROJECTIONS")
	if root == "" {
		t.Skip("set FMATRIX_VERIFY_PROJECTIONS to the repository root after --prepare")
	}
	f, err := os.Open(filepath.Join(root, "results/row-order/groups/quota/verified/profiles.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil || len(records) != 36 {
		t.Fatal("profiles", len(records), err)
	}
	accepted := 0
	for _, record := range records[1:] {
		name := record[0]
		raw, err := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		m := int(binary.LittleEndian.Uint32(raw[36:]))
		cols := make([]byte, 0, m*16)
		for i, x := range raw[64 : 64+128*m] {
			if x == 1 {
				cols = append(cols, byte(i%128))
			}
		}
		rhs := make([]int8, 512)
		for i, x := range raw[64+128*m : 64+128*m+512] {
			rhs[i] = int8(x)
		}
		want := raw[64+128*m+512:]
		for _, compact := range []bool{false, true} {
			p, ok, err := PackVerifiedProjection(cols, m, 128, 16, 3, compact)
			if err != nil || ok != (record[1] == "1") || strconv.Itoa(len(p.terms)) != record[4] {
				t.Fatal(name, "fallback/term count", ok, err)
			}
			if ok {
				accepted++
			}
			plan := p.Paired()
			out := make([]int32, m*4)
			w := make([]uint32, p.WorkLen4())
			if err := plan.Mul4(out, rhs, w); err != nil {
				t.Fatal(err)
			}
			for i, x := range out {
				if int32(binary.LittleEndian.Uint32(want[i*4:])) != x {
					t.Fatal(name, i)
				}
			}
			if compact && p.rank*m%8 != 0 {
				if bits.Len8(p.bits[len(p.bits)-1]) > p.rank*m%8 {
					t.Fatal("padding")
				}
			}
		}
	}
	t.Log("verified small plans", accepted, "of", 2*(len(records)-1))
}
