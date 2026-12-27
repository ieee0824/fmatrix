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
// The reference enumerates paths and actual splits with free tables.
func TestInsideOracle(t *testing.T) {
	root := os.Getenv("FMATRIX_TAIL_ROOT")
	if root == "" {
		t.Skip("optional cropped inputs")
	}
	f, err := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/tail/inside/profiles.csv"))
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
		s, _, e := axisInput(x, m, k, 3)
		if e != nil {
			t.Fatal(e)
		}
		u := newRagged(s)
		for i, key := range []string{"left-r", "left-t", "left-any"} {
			f := InsideFormat(i + 1)
			p, e := PackInside(x, m, k, f)
			if e != nil {
				t.Fatal(e)
			}
			if p.Bytes() != val(key+"_left") || 4*p.WorkLen4() != val(key+"_work") || p.Span() != val(key+"_span") ||
				p.Corrections() != val(key+"_corrected") || p.HasDigits() != (val(key+"_digits") == 1) {
				t.Fatal(r[0], key, p.Bytes(), 4*p.WorkLen4(), p.Span(), p.Corrections(), p.HasDigits())
			}
			expectColumnProduct(t, p, m, k, p.p.data, x)
			// Consult an explicit ceiling only for a fallback. Otherwise
			// the accepted plan is already the unconstrained optimum.
			z := p
			if !p.Encoded() {
				z = insideSearch(x, u, val(key+"_score")+1, f)
			}
			if z == nil || z.Bytes() != val(key+"_score") || z.Corrections() != val(key+"_proposal_writes") || z.Span() != val(key+"_proposal_span") {
				t.Fatal("proposal", r[0], key)
			}
		}
		a, err := PackRagged(x, m, k, AxisMin)
		if err != nil {
			t.Fatal(err)
		}
		b, err := PackTail(x, m, k, RadixMin)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []*InsidePlan{a.Inside(false), a.Inside(true), a.InsideKernel(false, true), a.InsideKernel(true, false), b.Inside(false), b.Inside(true)} {
			expectColumnProduct(t, p, m, k, p.p.data, x)
		}
	}
	t.Log("40 inputs, 120 independently selected optima, 240 fixed-stream products")
}
