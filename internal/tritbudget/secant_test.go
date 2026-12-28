package tritbudget

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"testing"
)

func checkSecant(t *testing.T, rows [][]Option, budget int64) {
	t.Helper()
	want, ok := brute(rows, budget)
	for _, limit := range []int{0, 1, 3, math.MaxInt} {
		p, err := Secant(rows, budget, limit)
		if !ok {
			if !errors.Is(err, ErrInfeasible) {
				t.Fatalf("want infeasible, got %+v %v", p, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("unexpected error %v for %v", err, rows)
		}
		checkPlan(t, rows, budget, p)
		if p.Cost < want.Cost || p.LowerBound > want.Cost || limit == math.MaxInt && !p.Exact || p.Exact && (p.Cost != want.Cost || p.Bytes != want.Bytes) {
			t.Fatalf("limit %d %v / %d: got %+v, want %+v", limit, rows, budget, p, want)
		}
	}
}

func TestSecantRandom(t *testing.T) {
	r := rand.New(rand.NewSource(282021))
	for trial := 0; trial < 3000; trial++ {
		rows := make([][]Option, r.Intn(9))
		for i := range rows {
			rows[i] = make([]Option, 1+r.Intn(5))
			for j := range rows[i] {
				rows[i][j] = Option{int64(r.Intn(25)), int64(r.Intn(25))}
			}
		}
		checkSecant(t, rows, int64(r.Intn(111)))
	}
}

func TestSecantExhaustive(t *testing.T) {
	// Every triple of positive binary increments in a 3x3 grid. Exercise
	// equal slopes, interchangeable upgrades and integer-infeasible cuts.
	rows := [][]Option{{{}, {}}, {{}, {}}, {{}, {}}}
	for seed := 0; seed < 9*9*9; seed++ {
		x := seed
		for _, a := range rows {
			a[0].Cost = int64(1 + x%3)
			a[1].Bytes = int64(1 + x/3%3)
			x /= 9
		}
		for b := int64(0); b <= 9; b++ {
			checkSecant(t, rows, b)
		}
	}
}

func TestSecantCutoff(t *testing.T) {
	rows := [][]Option{{{0, 9}, {9, 0}}, {{0, 5}, {7, 0}}, {{0, 3}, {3, 0}}, {{0, 6}, {4, 0}}}
	first, err := Secant(rows, 12, 0)
	if err != nil || first.Exact || first.Cost != 14 || first.LowerBound != 9 {
		t.Fatal(first, err)
	}
	last := first
	for nodes := 1; nodes <= 16; nodes++ {
		p, err := Secant(rows, 12, nodes)
		if err != nil || p.Cost > last.Cost || p.LowerBound < last.LowerBound || p.Exact && p.Cost != 11 {
			t.Fatal(nodes, p, err)
		}
		checkPlan(t, rows, 12, p)
		last = p
	}
	if !last.Exact || last.Cost != 11 || last.Bytes != 12 {
		t.Fatal(last)
	}
}

func TestSecantLarge(t *testing.T) {
	r := rand.New(rand.NewSource(22021))
	for trial := 0; trial < 600; trial++ {
		rows := make([][]Option, 1+r.Intn(7))
		max := int64(math.MaxInt64 / len(rows))
		for i := range rows {
			rows[i] = make([]Option, 2+r.Intn(3))
			for j := range rows[i] {
				rows[i][j] = Option{r.Int63n(max), r.Int63n(max)}
			}
		}
		checkSecant(t, rows, r.Int63())
	}
	checkSecant(t, [][]Option{{{0, math.MaxInt64}, {math.MaxInt64, 0}}}, math.MaxInt64-1)
	checkSecant(t, [][]Option{{{0, math.MaxInt64 - 1}, {math.MaxInt64 - 1, 0}}, {{0, 1}, {1, 0}}}, math.MaxInt64-2)
	checkSecant(t, [][]Option{{{0, math.MaxInt64}}}, math.MaxInt64)
}

func TestSecantEdges(t *testing.T) {
	checkSecant(t, nil, 0)
	checkSecant(t, [][]Option{nil}, 5)
	checkSecant(t, [][]Option{{{1, 10}}}, 0)
	checkSecant(t, [][]Option{{{0, 10}, {4, 7}, {10, 0}}, {{0, 10}, {6, 0}}}, 10)
	checkSecant(t, [][]Option{{{0, 9}, {9, 0}}, {{0, 5}, {7, 0}}, {{0, 3}, {3, 0}}, {{0, 6}, {4, 0}}}, 12)
	checkSecant(t, [][]Option{{{0, 5}, {0, 3}, {0, 3}}, {{1, 5}, {2, 5}}}, 3)
	checkSecant(t, [][]Option{{{1773, 13833}, {1973, 12774}, {2633, 10842}, {3423, 10554}}, {{13234, 84223}, {30736, 68648}}}, 32576)
	row := make([]Option, 32)
	for i := range row {
		row[i] = Option{int64(i), int64(31 - i)}
	}
	for b := int64(0); b <= 32; b++ {
		checkSecant(t, [][]Option{row}, b)
	}
	p, err := SecantFunc(1, func(int) int { return len(row) }, func(i, j int) Option { return row[j] }, 31, 0)
	if err != nil || !p.Exact || p.Choice[0] != 31 {
		t.Fatal(p, err)
	}
	for _, rows := range [][][]Option{{make([]Option, 33)}, {{{1, 0}}, {{math.MaxInt64, 0}}}, {{{0, math.MaxInt64}}, {{0, 1}}}} {
		if _, err := Secant(rows, 100, 5); !errors.Is(err, ErrSecantRange) {
			t.Fatal(err)
		}
	}
	for _, rows := range [][][]Option{{{{-1, 0}}}, {{{0, -1}}}} {
		if _, err := Secant(rows, 0, 5); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := Secant(nil, 0, -1); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := Secant(nil, -1, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := SecantFunc(1, nil, nil, 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

// TestSecantDriver consumes only explicit synthetic/development inputs
// from tools/trit_shared_capacity.py. The solver performs no I/O.
func TestSecantDriver(t *testing.T) {
	value := os.Getenv("TRIT_SECANT_CASES")
	if value == "" {
		t.Skip("run tools/trit_shared_capacity.py --go")
	}
	var data struct {
		Tiles [][]Option
		Cases []struct {
			Rows   []int
			Budget int64
		}
		Limits []int
	}
	if err := json.Unmarshal([]byte(value), &data); err != nil {
		t.Fatal(err)
	}
	for i, item := range data.Cases {
		rows := make([][]Option, len(item.Rows))
		for j, id := range item.Rows {
			rows[j] = data.Tiles[id]
		}
		for _, limit := range data.Limits {
			p, err := Secant(rows, item.Budget, limit)
			if err != nil {
				t.Fatal(err)
			}
			checkPlan(t, rows, item.Budget, p)
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("TRIT_SECANT %d %d %s\n", i, limit, raw)
		}
	}
}
