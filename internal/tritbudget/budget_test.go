package tritbudget

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"reflect"
	"testing"
)

func brute(rows [][]Option, budget int64) (Plan, bool) {
	var best Plan
	have := false
	var rec func(int, int64, int64)
	rec = func(i int, b, c int64) {
		if i == len(rows) {
			if !have || c < best.Cost || c == best.Cost && b < best.Bytes {
				best.Bytes, best.Cost, have = b, c, true
			}
			return
		}
		for _, v := range rows[i] {
			if v.Bytes <= budget-b && v.Cost <= math.MaxInt64-c {
				rec(i+1, b+v.Bytes, c+v.Cost)
			}
		}
	}
	rec(0, 0, 0)
	return best, have
}

func checkPlan(t *testing.T, rows [][]Option, budget int64, p Plan) {
	t.Helper()
	if len(p.Choice) != len(rows) || p.LowerBound < 0 || p.LowerBound > p.Cost || p.Exact && p.LowerBound != p.Cost {
		t.Fatalf("inconsistent plan: %+v", p)
	}
	var size, cost int64
	for i, j := range p.Choice {
		if j < 0 || j >= len(rows[i]) {
			t.Fatalf("bad option index at %d: %+v", i, p)
		}
		v := rows[i][j]
		if v.Bytes > budget-size || v.Cost > math.MaxInt64-cost {
			t.Fatalf("infeasible: %+v", p)
		}
		size += v.Bytes
		cost += v.Cost
	}
	if p.Cost != cost || p.Bytes != size {
		t.Fatalf("invalid traceback: %+v, got %d %d", p, cost, size)
	}
}

func check(t *testing.T, rows [][]Option, budget int64) {
	t.Helper()
	want, ok := brute(rows, budget)
	for _, limit := range []int{0, 1, 2, 5, 64} {
		var p Plan
		var err error
		if limit == 0 {
			p, err = Choose(rows, budget)
		} else {
			p, err = Bounded(rows, budget, limit)
		}
		if !ok {
			if !errors.Is(err, ErrInfeasible) {
				t.Fatalf("want infeasible for %v %d, got %+v %v", rows, budget, p, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("failure %v at limit %d for %v / %d", err, limit, rows, budget)
		}
		checkPlan(t, rows, budget, p)
		if p.LowerBound > want.Cost || p.Cost < want.Cost || (limit == 0 && !p.Exact) ||
			p.Exact && (p.Cost != want.Cost || p.Bytes != want.Bytes) {
			t.Fatalf("limit %d, %v / %d: got %+v want %+v", limit, rows, budget, p, want)
		}
	}
}

func TestSmall(t *testing.T) {
	r := rand.New(rand.NewSource(171719))
	for n := 0; n < 2000; n++ {
		rows := make([][]Option, r.Intn(8))
		for i := range rows {
			rows[i] = make([]Option, 1+r.Intn(4))
			for j := range rows[i] {
				rows[i][j] = Option{int64(r.Intn(17)), int64(r.Intn(20))}
			}
		}
		check(t, rows, int64(r.Intn(67)))
	}
}

func TestHullAndIntegerPoints(t *testing.T) {
	// (4,7) is above the segment from (0,10) to (10,0).
	// Discarding it from the integer search would cost three extra units.
	rows := [][]Option{{{10, 0}, {4, 7}, {0, 10}, {4, 8}, {4, 7}}, {{6, 0}, {0, 10}}}
	check(t, rows, 10)
	p, err := Choose(rows, 10)
	if err != nil || !reflect.DeepEqual(p.Choice, []int{1, 0}) || p.Cost != 7 {
		t.Fatal(p, err)
	}
	check(t, [][]Option{{{1, 9}, {5, 5}, {9, 1}}, {{2, 6}, {6, 2}}}, 8)
	check(t, [][]Option{{{0, 0}, {0, 0}}, {{0, 1}, {0, 3}}}, 0)
	check(t, nil, 0)
	check(t, [][]Option{nil}, 0)
	check(t, [][]Option{{{2, 0}}, {{3, 0}}}, 4)
}

// Exhaust every triple of binary upgrades in the 4x4 grid. This includes
// equal slopes with different increments, ties and multi-member chains.
func TestTriple(t *testing.T) {
	rows := [][]Option{{{}, {}}, {{}, {}}, {{}, {}}}
	for id := 0; id < 16*16*16; id++ {
		x := id
		for _, row := range rows {
			row[0].Cost = int64(1 + x%4)
			row[1].Bytes = int64(1 + x/4%4)
			x /= 16
		}
		for budget := int64(0); budget <= 12; budget++ {
			want, _ := brute(rows, budget)
			p, err := Bounded(rows, budget, 1)
			if err != nil || p.Cost < want.Cost || p.LowerBound > want.Cost || p.Exact && (p.Cost != want.Cost || p.Bytes != want.Bytes) {
				t.Fatalf("%v / %d: got %+v %v, want %+v", rows, budget, p, err, want)
			}
			checkPlan(t, rows, budget, p)
			if !p.Exact {
				got, err := Choose(rows, budget)
				if err != nil || !got.Exact || got.Cost != want.Cost || got.Bytes != want.Bytes {
					t.Fatalf("%v / %d: got %+v %v, want %+v", rows, budget, got, err, want)
				}
			}
		}
	}
}

func TestDroppedOptimum(t *testing.T) {
	for _, scale := range []int64{1, 2, 1000, 100000000000000000} {
		rows := [][]Option{
			{{0, 9 * scale}, {9, 0}},
			{{0, 5 * scale}, {7, 0}},
			{{0, 3 * scale}, {3, 0}},
			{{0, 6 * scale}, {4, 0}},
		}
		check(t, rows, 12)
		p, err := Bounded(rows, 12, 1)
		if err != nil || p.Cost != 12*scale || p.LowerBound != 11*scale || p.Exact {
			t.Fatal(p, err)
		}
	}
}

func TestChain(t *testing.T) {
	// The earlier increments are weakly cheaper and weakly more
	// profitable. Every capacity has a certificate with one state.
	rows := [][]Option{
		{{3, 1}, {0, 6}}, {{2, 15}, {4, 8}}, {{6, 4}, {9, 1}}, {{11, 4}, {9, 11}},
	}
	for b := int64(17); b <= 27; b++ {
		want, _ := brute(rows, b)
		p, err := Bounded(rows, b, 1)
		if err != nil || !p.Exact || p.Cost != want.Cost || p.Bytes != want.Bytes {
			t.Fatal(b, p, err, want)
		}
		checkPlan(t, rows, b, p)
	}
}

func TestTailBudget(t *testing.T) {
	// One 128-column panel and one column at the end. A hypothetical
	// padded, fast tail can borrow the savings of the first panel.
	rows := [][]Option{{{1, 8}, {32, 6}}, {{1, 4}, {32, 1}}}
	p, err := Choose(rows, (129+3)/4)
	if err != nil || !p.Exact || p.Cost != 9 || p.Bytes != 33 || !reflect.DeepEqual(p.Choice, []int{0, 1}) {
		t.Fatal(p, err)
	}
	wrong, err := Choose(rows, 64)
	if err != nil || wrong.Bytes != 64 || wrong.Cost != 7 {
		t.Fatal(wrong, err)
	}
}

func TestLarge(t *testing.T) {
	const m = math.MaxInt64
	check(t, [][]Option{{{0, m - 2}, {m - 1, 1}}, {{0, m - 3}, {m - 2, 0}}}, m)
	check(t, [][]Option{{{0, m}, {m, 0}}, {{0, 7}, {1, 1}, {2, 0}}}, m)
	check(t, [][]Option{{{m, 0}, {0, m}}, {{m - 1, 1}, {0, m}}}, m)
	check(t, [][]Option{{{0, m / 2}, {m / 2, 3}, {m - 2, 1}}, {{0, m / 3}, {m / 3, 0}}}, m-3)
	check(t, [][]Option{{{m, 0}}, {{1, m}}}, m)
	// A saturated tree sum can become finite after removing a tile.
	p, err := Choose([][]Option{{{0, m}, {1, 0}}, {{0, m}, {1, 0}}, {{0, m}, {1, 0}}}, 2)
	if err != nil || p.Cost != m || p.Bytes != 2 || !p.Exact {
		t.Fatal(p, err)
	}
	for _, r := range [][][]Option{{{{0, m}}, {{0, 1}}}, {{{0, m}, {1, m - 1}}, {{0, m}, {1, m - 1}}}} {
		if _, err := Choose(r, 1); !errors.Is(err, ErrOverflow) {
			t.Fatal(r, err)
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, row := range [][]Option{{{-1, 0}}, {{4, -1}}} {
		if _, err := Choose([][]Option{row}, 0); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := Choose(nil, -1); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := Bounded(nil, 0, 0); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

// TestBudgetDriver consumes only synthetic or development cases provided
// explicitly by tools/trit_global_budget.py. Production code has no file I/O.
func TestBudgetDriver(t *testing.T) {
	value := os.Getenv("TRIT_BUDGET_CASES")
	if value == "" {
		t.Skip("run tools/trit_global_budget.py --go")
	}
	var input struct {
		Tiles [][]Option
		Cases []struct {
			Rows   []int
			Budget int64
		}
		Limits []int
	}
	if err := json.Unmarshal([]byte(value), &input); err != nil {
		t.Fatal(err)
	}
	for i, item := range input.Cases {
		rows := make([][]Option, len(item.Rows))
		for j, v := range item.Rows {
			rows[j] = input.Tiles[v]
		}
		for _, limit := range input.Limits {
			var p Plan
			var err error
			if limit == 0 {
				p, err = Choose(rows, item.Budget)
			} else {
				p, err = Bounded(rows, item.Budget, limit)
			}
			if err != nil {
				t.Fatal(err)
			}
			checkPlan(t, rows, item.Budget, p)
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("TRIT_PLAN %d %d %s\n", i, limit, raw)
		}
	}
}
