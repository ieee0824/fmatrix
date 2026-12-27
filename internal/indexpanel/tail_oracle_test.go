//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Check the best pre-fallback solution as well as the actual format.
// The external path enumerator uses no factor or vote code from this package.
func TestTailOracle(t *testing.T) {
	root := os.Getenv("FMATRIX_TAIL_ROOT")
	if root == "" {
		t.Skip("optional cropped inputs")
	}
	f, err := os.Open(filepath.Join(root, "results/row-order/categorical/cartesian/tail/profiles.csv"))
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
	out, err := os.Create(filepath.Join(root, "build/tail-paths.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	w := csv.NewWriter(out)
	if err = w.Write([]string{"case", "method", "m", "k", "score", "errors", "q", "digits", "radices", "nominal", "opened", "used"}); err != nil {
		t.Fatal(err)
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
		for i, key := range []string{"tail", "tail-work"} {
			mode, price := RadixMode(1+i), 3+8*i
			s, _, err := axisInput(x, m, k, price)
			if err != nil {
				t.Fatal(err)
			}
			// Use an external feasible ceiling, even when the actual packer
			// would already have returned the conventional representation.
			search := newTail(newRagged(s), val(key+"_score")+1)
			path := search.solveTail()
			best := path.axisChoice
			want := axisChoice{val(key + "_score"), val(key + "_proposal_writes"), val(key + "_proposal_span")}
			if best != want {
				t.Fatal(r[0], key, "proposal", best, want)
			}
			p, err := PackTail(x, m, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			_, fix := p.Profile()
			if p.Bytes() != val(key+"_left") || 4*p.WorkLen4() != val(key+"_work") ||
				p.Span() != val(key+"_span") || fix != val(key+"_corrected") {
				t.Fatal(r[0], key, p.Bytes(), 4*p.WorkLen4(), p.Span(), fix)
			}
			expectColumnProduct(t, p, m, k, p.data, x)
			nominal := 1
			widths := []string{}
			for _, v := range path.widths[:path.n] {
				nominal *= v
				widths = append(widths, strconv.Itoa(v))
			}
			if nominal < m || nominal > 2*m-2 {
				t.Fatal(nominal)
			}
			if p.Encoded() {
				// A better incumbent cannot terminate search before a strictly
				// winning path. Include the selected path, not a co-priced witness.
				d := p.data[4+int(p.data[3]):]
				for _, v := range path.widths[:path.n] {
					if int(d[0])+256*int(d[1]) != v {
						t.Fatal("unstable ties", r[0], key)
					}
					d = d[2:]
					for range v {
						d = d[1+int(d[0]):]
					}
				}
			}
			z := strconv.Itoa
			if err = w.Write([]string{r[0], key, z(m), z(k), z(best.score), z(best.errors), z(best.q), z(path.n), strings.Join(widths, "x"), z(nominal), z(search.opened), r[col[key+"_encoded"]]}); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		t.Fatal(err)
	}
	t.Log("40 inputs, 80 proposals and actual plans")
}
