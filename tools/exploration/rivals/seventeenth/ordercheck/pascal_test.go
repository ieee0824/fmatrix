package main

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"fmatrix/internal/pascaltable"
)

// The nested family starts from a bounded number of runs and allocates
// triangular cut budgets. The staircase program in pascaltable starts
// with independent shape occurrences and has no constraint on runs.
// Compare their numerical results without assuming a general lower bound.
func TestPascalNested(t *testing.T) {
	limit := 22
	full := os.Getenv("FMATRIX_ORDER") == "full"
	if full {
		limit = 63
	}
	var gaps bytes.Buffer
	fmt.Fprintln(&gaps, "n,weight,run_budget,rows,old_lower,nested_words,staircase_words,actual_runs,row_endpoints")
	bills := nestBills{}
	checked, open, strict := 0, 0, 0
	for n := 1; n <= limit; n++ {
		for k := 0; k <= n/2; k++ {
			lower := bills.lower(n, k, 2)
			bills[[2]int{n, k}] = lower
			if k < 2 {
				continue
			}
			prices := nestedDP(n, k)
			frontier := pascaltable.Frontier(n, k, uint64(len(lower)))
			if len(prices) != len(lower)+1 {
				t.Fatal("budget coverage", n, k)
			}
			for j, lo := range lower {
				r := j + 1
				v := pascaltable.At(frontier, uint64(r))
				if int64(v.Words) != prices[r].words || int64(v.Words) < lo || v.Runs > uint64(r) || pascaltable.Compile(n, k, v) == nil {
					t.Fatal("pascal", n, k, r, lo, v, prices[r])
				}
				checked++
				if v.Runs < uint64(r) {
					strict++
				}
				if int64(v.Words) == lo {
					continue
				}
				fmt.Fprintf(&gaps, "%d,%d,%d,%d,%d,%d,%d,%d,", n, k, r, nestedBinom[n][k], lo, prices[r].words, v.Words, v.Runs)
				for i := 1; i <= k; i++ {
					if i != 1 {
						gaps.WriteByte(' ')
					}
					fmt.Fprint(&gaps, v.End[i])
				}
				gaps.WriteByte('\n')
				open++
			}
		}
	}
	t.Log("columns, budgets, formerly unresolved, strict slack", limit, checked, open, strict)
	if full {
		if checked != 20305 || open != 480 {
			t.Fatal("coverage", checked, open)
		}
		const file = "pascal_gaps.csv"
		if os.Getenv("FMATRIX_WRITE_PASCAL") == "1" {
			if err := os.WriteFile(file, gaps.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(got, gaps.Bytes()) {
			t.Fatal("gap record changed", err)
		}
	}
}

// Check the 56-row unsupported Pareto point: no linear penalty can
// select (6 words,15 runs) between its two neighboring alternatives.
func TestPascalScalarization(t *testing.T) {
	f := pascaltable.Frontier(8, 3, 56)
	v := pascaltable.At(f, 15)
	if v.Words != 6 || v.Runs != 15 {
		t.Fatal(v)
	}
	var lb, ub float64
	ub = 1e9
	for _, q := range f {
		if q.Words > v.Words {
			lb = max(lb, float64(v.Runs-q.Runs)/float64(q.Words-v.Words))
		}
		if q.Words < v.Words {
			ub = min(ub, float64(q.Runs-v.Runs)/float64(v.Words-q.Words))
		}
	}
	if lb <= ub {
		t.Fatal(lb, ub)
	}
	t.Log("incompatible word prices", lb, ub)
}
