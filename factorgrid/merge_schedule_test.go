package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeSchedule(t *testing.T) {
	rng := rand.New(rand.NewPCG(402, 710))
	moved := 0
	for trial := range 150 {
		m, n := 1+rng.IntN(19), 1+rng.IntN(26)
		a := make([]int64, m*n)
		var e []MergeTerm
		for k := range a {
			if rng.IntN(8) < trial%9 {
				continue
			}
			a[k] = int64(rng.IntN(3) - 1)
			if a[k] != 0 {
				e = append(e, MergeTerm{k / n, k % n, a[k]})
			}
		}
		for _, rev := range []bool{false, true} {
			opt := MergeScheduleOptions{MergeSearchOptions: MergeSearchOptions{ByRows: rev}}
			orig, v, err := CompileMergeGrowth(e, m, n, 3+trial%5, opt.MergeSearchOptions)
			if err != nil {
				t.Fatal(err)
			}
			widths := slices.Clone(v.Degrees)
			initial := orig.Stats().Additions
			for pass := range 3 {
				if pass > 0 {
					opt.Reach = 3
					opt.Passes = pass
				}
				p, s, err := CompileMergeSchedule(e, m, n, widths, opt)
				if err != nil {
					t.Fatal(trial, rev, err, v)
				}
				z := s.Rotation
				if z.Initial != orig.Stats().Additions || p.Stats().Additions != z.Final || z.Final > initial ||
					pass == 0 && initial != z.Final || z.Passes > pass || !slices.Equal(s.ByLevel, v.ByLevel) ||
					!slices.Equal(v.Degrees, s.Degrees) || s.Splits != v.Splits {
					t.Fatal(trial, rev, pass, v, s, initial)
				}
				if len(e) > 0 {
					checkArithmetic(t, a, m, n, rng, p)
				}
				if initial > z.Final {
					moved++
				}
				initial = z.Final
			}
		}
	}
	if moved == 0 {
		t.Fatal("no improvement")
	}
	t.Log("strict improvements", moved)
}

func TestMergeScheduleLevels(t *testing.T) {
	rng := rand.New(rand.NewPCG(402, 777))
	for trial := range 130 {
		d, m := 2+rng.IntN(32), 1+rng.IntN(12)
		var w []int
		for span := 1; span < d; {
			b := 2 + rng.IntN(7)
			w = append(w, b)
			span *= b
		}
		a, e := testTierInput(rng, d, m, trial)
		want := denseLevelOptimum(a, d, w)
		p, z, err := CompileMergeSchedule(e, m, d, w, MergeScheduleOptions{})
		if err != nil || z.Active != d || p.Stats().Additions != want {
			t.Fatal(trial, w, want, z, err)
		}
	}
}

func TestMergeScheduleLimits(t *testing.T) {
	e := []MergeTerm{{0, 0, 1}, {0, 1, 1}, {0, 2, 1}, {1, 1, 1}, {1, 4, 1}}
	for _, w := range [][]int{nil, {1}, {4, 2}, {2}, {2, -1}, {2, 1}, {2, 2, 2}} {
		if _, _, err := CompileMergeSchedule(e, 2, 5, w, MergeScheduleOptions{}); err != ErrShape {
			t.Fatal(w, err)
		}
	}
	const need = 2 + 5 + 5 + 3 + 2*(4+5)*3
	opt := MergeScheduleOptions{MergeSearchOptions: MergeSearchOptions{Checks: need}, Reach: 4, Passes: 2}
	if _, _, err := CompileMergeSchedule(e, 2, 5, []int{2, 2}, opt); err != nil {
		t.Fatal(err)
	}
	opt.Checks--
	if _, _, err := CompileMergeSchedule(e, 2, 5, []int{2, 2}, opt); err != ErrMergeLimit {
		t.Fatal(err)
	}
	opt.Passes = -1
	if _, _, err := CompileMergeSchedule(nil, 2, 3, nil, opt); err != ErrShape {
		t.Fatal(err)
	}
}
