package cyclic

import (
	"math"
	"reflect"
	"testing"
	"unsafe"
)

func TestRunNormalization(t *testing.T) {
	// Even positions are unreachable. The first two reachable runs
	// combine, and any extreme levels in skipped runs must disappear.
	x := Pattern{-2, -3, []Run{
		{1, math.MinInt32}, {2, 1}, {3, math.MaxInt32}, {4, 1},
		{5, 0}, {6, -7}, {7, 4}, {8, 21},
	}}
	y := Pattern{0, -3, x.Runs}
	a, err := NewRunLeft(24, []Pattern{x, y})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewRunRight(24, []Pattern{x, y})
	if err != nil {
		t.Fatal(err)
	}
	clear(x.Runs)
	for _, f := range []*RunFamily{a, b} {
		if !reflect.DeepEqual(f.cuts, []Run{{2, 1}, {3, -7}}) ||
			f.peak != 21 || f.maxCuts != 2 || f.Bytes() != 2*int64(unsafe.Sizeof(runSignal{}))+16 {
			t.Fatal(f)
		}
		want := []runSignal{{4, 3, 2, 21, 16, 0, 2}, {1, 0, 0, -7, -7, 2, 2}}
		if !reflect.DeepEqual(f.items, want) {
			t.Fatal(f.items)
		}
	}
	p, err := PrepareRuns(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if m, k, n := p.Dims(); m != 2 || k != 24 || n != 2 {
		t.Fatal(m, k, n)
	}
}

func TestRunValidation(t *testing.T) {
	if _, err := NewRunLeft(0, []Pattern{{}}); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := NewRunRight(1, nil); err != ErrShape {
		t.Fatal(err)
	}
	for _, r := range [][]Run{
		nil, {{-1, 0}}, {{0, 1}, {3, 2}}, {{1, 2}, {1, 3}},
		{{5, 2}, {3, 1}}, {{1, 1}, {4, 2}}, {{7, 2}},
	} {
		if _, err := NewRunLeft(6, []Pattern{{1, 0, r}}); err != ErrPattern {
			t.Fatal(r, err)
		}
	}
	s := []Pattern{{0, 0, []Run{{1, math.MinInt32}}}}
	a, _ := NewRunLeft(2, s)
	b, _ := NewRunRight(2, s)
	c, _ := NewRunRight(3, s)
	for _, pair := range [][2]*RunFamily{{nil, nil}, {a, nil}, {a, a}, {b, a}, {a, c}, {&RunFamily{}, b}} {
		if _, err := PrepareRuns(pair[0], pair[1]); err != ErrShape {
			t.Fatal(pair, err)
		}
	}
	if _, err := PrepareRuns(a, b); err != ErrRange {
		t.Fatal(err)
	}
	if m, k, n := (RunPlan{}).Dims(); m|k|n != 0 {
		t.Fatal(m, k, n)
	}
}
