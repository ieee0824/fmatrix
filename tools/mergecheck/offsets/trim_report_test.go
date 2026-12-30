package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"testing"
)

func trimFixture(name string) fixture {
	var weights []uint64
	var z []int64
	switch name {
	case "trim-gap", "anchor-win":
		weights = []uint64{84, 83, 416, 203, 214}
		z = []int64{
			0, 1, 1, 0, 0,
			-1, 2, 0, 2, 0,
			-1, 0, 0, 0, 0,
			0, 2, 0, 0, 0,
			0, 0, 0, 0, 0,
		}
		if name == "anchor-win" {
			weights = append(weights, 1)
			next := make([]int64, 36)
			for i := range 5 {
				copy(next[6*i:6*i+5], z[5*i:5*i+5])
			}
			next[4*6+5], next[5*6+4] = 1, 1
			z = next
		}
	case "frequency-gap":
		weights = []uint64{66, 66, 433, 433, 2}
		z = []int64{
			0, 1, 1, 0, 0,
			-1, 0, 0, -1, 0,
			-1, 0, 0, 0, 0,
			0, 1, 0, 0, 0,
			0, 0, 0, 0, 0,
		}
	default:
		return sample(name, 32)
	}
	f := fixture{name: name, dense: z, left: weights, right: slices.Clone(weights)}
	for k, v := range z {
		if v != 0 {
			f.sparse = append(f.sparse, entry{k / len(weights), k % len(weights), v})
		}
	}
	return f
}

// TestTrimReport emits separate CSV only under the test runner.
// It leaves the existing command, schema and fixture list untouched.
func TestTrimReport(t *testing.T) {
	var buf bytes.Buffer
	out := csv.NewWriter(&buf)
	line := func(values ...any) {
		t.Helper()
		if err := write(out, values...); err != nil {
			t.Fatal(err)
		}
	}
	line("trim", "family", "solver", "method", "weight", "mass", "initial", "certificate",
		"residuals", "calls", "scored", "dropped_rows", "dropped_cols",
		"terms", "keys", "ring_ops", "emit_ring_ops")
	for _, ex := range []struct {
		name               string
		old, eight, twelve uint64
		keys, terms, ring  uint64
	}{
		{"balanced-tight", 8128, 6208, 6208, 86, 74, 52},
		{"trim-gap", 124419, 124419, 124419, 170, 266, 120},
		{"frequency-gap", 123024, 123024, 123024, 156, 228, 110},
		{"anchor-win", 111239, 124847, 111239, 204, 342, 150},
		{"spikes", 32, 32, 32, 321, 940, 315},
		{"single", 1, 1, 1, 0, 2, 0},
		{"affine", 32, 32, 32, 2337, 12320, 4192},
		{"product", 961, 961, 961, 11858, 42944, 16640},
	} {
		f := trimFixture(ex.name)
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		old := p.balanced(p.choose(true))
		eight, twelve := p.trimSolve(false), p.trimSolve(true)
		if old.weight != ex.old || eight.weight != ex.eight || twelve.weight != ex.twelve {
			t.Fatal(ex, old, eight, twelve)
		}
		if eight.work.keys != ex.keys || eight.work.terms != ex.terms || eight.work.ring != ex.ring {
			t.Fatal(ex, eight.work)
		}
		if ex.name == "trim-gap" || ex.name == "frequency-gap" {
			// An explicit better solution independent of all fitted modes.
			other := result{u: []int64{1, 0, 0, 0, 0}, v: []int64{-1, 0, 0, 0, 0}}
			p.score(&other)
			checkCandidate(t, f, p, other)
			if ex.name == "trim-gap" && other.weight != 110643 ||
				ex.name == "frequency-gap" && other.weight != 114576 {
				t.Fatal(ex.name, other)
			}
		}
		show := func(name string, r trimRun) {
			t.Helper()
			checkCandidate(t, f, p, r.result)
			n, emit, err := f.verify(p, r.result)
			if err != nil {
				t.Fatal(err)
			}
			line("trim", ex.name, name, r.method, r.weight, p.total, eight.nonzero,
				r.certificate(p.total), n, r.calls, r.scored, r.droppedRows, r.droppedCols,
				r.work.terms, r.work.keys, r.work.ring, emit.ring)
		}
		show("balanced", trimRun{result: old, calls: -1, scored: -1, droppedRows: -1, droppedCols: -1})
		show("trim8", eight)
		show("trim12", twelve)
	}
	out.Flush()
	if err := out.Error(); err != nil {
		t.Fatal(err)
	}
	fmt.Print(buf.String())
}

// At an optimum, the agreement graph is connected: otherwise one
// component can be translated to match one more positive-weight cell.
// With the first row fixed at zero, a simple path visits at most two
// other rows. Each ternary difference is in [-2,2].
func trimExact3(z []int64, left, right []uint64) uint64 {
	best := ^uint64(0)
	for x := -4; x <= 4; x++ {
		for y := -4; y <= 4; y++ {
			u := [3]int{0, x, y}
			var loss uint64
			for j := range 3 {
				var h [11]uint64
				var high uint64
				for i := range 3 {
					k := 5 + int(z[3*i+j]) - u[i]
					h[k] += left[i]
					high = max(high, h[k])
				}
				loss += right[j] * (left[0] + left[1] + left[2] - high)
			}
			best = min(best, loss)
		}
	}
	return best
}

func TestTrimAudit(t *testing.T) {
	for _, test := range []struct {
		radix, tables, weights    int
		rare, before, after, wins int
	}{
		{2, 512, 64, 658, 658, 658, 0},
		{3, 19683, 1, 91, 87, 91, 4},
	} {
		rare, before, after, wins := 0, 0, 0, 0
		for code := range test.tables {
			z := make([]int64, 9)
			v := code
			for i := range z {
				z[i] = int64(v%test.radix - (test.radix - 2))
				v /= test.radix
			}
			for pattern := range test.weights {
				left, right := ones(3), ones(3)
				if test.radix == 2 {
					for i := range 3 {
						left[i] += uint64(2 * ((pattern >> i) & 1))
						right[i] += uint64((pattern >> (i + 3)) & 1)
					}
				} else {
					left = []uint64{97, 127, 32}
					right = slices.Clone(left)
				}
				var w, initial uint64
				for k, value := range z {
					mass := left[k/3] * right[k%3]
					w += mass
					if value != 0 {
						initial += mass
					}
				}
				if initial > w/8 {
					continue
				}
				rare++
				p, err := denseProblem(left, right, z)
				if err != nil {
					t.Fatal(err)
				}
				best := trimExact3(z, left, right)
				old := p.balanced(p.choose(true))
				eight, twelve := p.trimSolve(false), p.trimSolve(true)
				// The largest W here is 65536. These cross-products
				// would require wider arithmetic on arbitrary inputs.
				if eight.weight < best || twelve.weight < best ||
					(8*w-27*initial)*eight.weight > (8*w-19*initial)*best ||
					twelve.weight != min(old.weight, eight.weight) ||
					eight.edgeMax <= w/2 && eight.weight != best ||
					twelve.edgeMax <= w/2 && twelve.weight != best {
					t.Fatal(test, code, pattern, best, old, eight, twelve)
				}
				if old.weight == best {
					before++
				}
				if twelve.weight == best {
					after++
				}
				if twelve.weight < old.weight {
					wins++
				}
			}
		}
		if rare != test.rare || before != test.before || after != test.after || wins != test.wins {
			t.Fatal(test, rare, before, after, wins)
		}
		t.Logf("radix=%d total=%d eligible=%d balanced_exact=%d trim12_exact=%d wins=%d",
			test.radix, test.tables*test.weights, rare, before, after, wins)
	}
}
