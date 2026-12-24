package corner

import (
	"math"
	"reflect"
	"testing"
)

func TestSchedules(t *testing.T) {
	const k = math.MaxInt32
	in := []Entry{
		{0, 0, 1}, {0, 1, -2}, {0, 2, 1}, {0, 5, 4},
		{1, k - 1, 3},
		{2, k - 1, 4},
		{4, 1, -6}, {4, 2, 6},
		{5, 0, -5}, {5, 1, 6}, {5, 2, -1}, {5, 5, -3},
		{7, k - 1, -7},
	}
	want := []schedule{
		{[]boundary{{1, 2}}, 1},
		{[]boundary{{k - 1, k}}, 3},
		{[]boundary{{0, 1}, {1, 2}, {5, k}}, 2},
	}
	got := schedules(in, 8, k)
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	if v := schedules(nil, math.MaxInt32, k); len(v) != 0 {
		t.Fatal(v)
	}
}
