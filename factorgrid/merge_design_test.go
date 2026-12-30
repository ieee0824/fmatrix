package factorgrid

import (
	"math/bits"
	"slices"
	"testing"
)

// Test all normalized schedules, including every width giving the
// same next quotient. Independent of planner scoring and cost.
func eachSchedule(d int, visit func([]int, uint64)) {
	var walk func(int, []int, uint64)
	walk = func(m int, w []int, bill uint64) {
		if m < 2 {
			visit(w, bill)
			return
		}
		for b := 2; b <= m; b++ {
			extra := uint64(0)
			for j := 0; j < m; j += b {
				r := uint64(min(m-j, b))
				extra += (r*r*r - r) / 6
			}
			walk(1+(m-1)/b, append(w, b), bill+extra)
		}
	}
	walk(d, nil, 0)
}

func TestMergeDesignFloor(t *testing.T) {
	rows, checked := 0, 0
	for d := 2; d <= 96; d++ {
		best := make([]uint64, 1+2*bits.Len(uint(d)))
		eachSchedule(d, func(w []int, cost uint64) {
			n, r, err := MergeScheduleWorstRatio(d, w)
			if err != nil {
				t.Fatal(d, w, err)
			}
			k := n / r
			weight := 0
			for m, i := d, 0; m > 1; i++ {
				weight += levelWeight(m == d, m, w[i])
				m = 1 + (m-1)/w[i]
			}
			if uint64(weight) != k {
				t.Fatal(d, w, n, r, weight)
			}
			if best[k] == 0 || cost < best[k] {
				best[k] = cost
			}
			rows++
		})
		cost := ^uint64(0)
		for k, c := range best {
			if c == 0 || c >= cost {
				continue
			}
			cost = c
			z, e := DesignMergeSchedule(d, c)
			if e != nil || z.Num/z.Den != uint64(k) || z.Splits != c {
				t.Fatal(d, k, c, z, e)
			}
			a, e := scheduleLevels(d, z.Degrees, c)
			if e != nil || a.splits != c {
				t.Fatal(d, z, a, e)
			}
			if c > uint64(d-1) {
				p, e := DesignMergeSchedule(d, c-1)
				if e != nil || p.Num/p.Den <= uint64(k) {
					t.Fatal(d, c, p, e)
				}
			}
			checked++
		}
	}
	t.Log("enumerated schedules and breakpoints", rows, checked)
	if rows != 29800 || checked != 545 {
		t.Fatal(rows, checked)
	}
}

func TestMergeDesignScale(t *testing.T) {
	for _, v := range []struct {
		d      int
		w      []int
		splits uint64
	}{
		{128, []int{3, 2, 2, 2, 6}, 241},
		{4096, []int{2, 2, 2, 2, 8, 16, 2}, 7889},
		{65536, []int{3, 2, 2, 6, 12, 38, 2}, 175564},
		{1000000, []int{3, 2, 2, 2, 9, 24, 97, 2}, 2923422},
	} {
		p, e := DesignMergeSchedule(v.d, 3*uint64(v.d))
		if e != nil || !slices.Equal(p.Degrees, v.w) || p.Splits != v.splits {
			t.Fatal(v, p, e)
		}
		t.Log(v.d, p.Degrees, p.Splits, p.Num, p.Den)
	}
	for _, d := range []int{-1, linearMax + 1} {
		if _, e := DesignMergeSchedule(d, 10); e != ErrShape {
			t.Fatal(d, e)
		}
	}
	for _, d := range []int{0, 1} {
		if z, e := DesignMergeSchedule(d, 0); e != nil || z.Num != 1 || z.Den != 1 || z.Splits != 0 {
			t.Fatal(d, z, e)
		}
	}
	if _, e := DesignMergeSchedule(100, 98); e != ErrMergeLimit {
		t.Fatal(e)
	}
}
