package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestMergeTieLimits(t *testing.T) {
	bad := func(x []MergeTerm, m, n int, mode MergeTapeMode, opt MergeSearchOptions, want error) {
		t.Helper()
		p, z, err := CompileMergeTie(x, m, n, mode, opt)
		if p != nil || z != (MergeTieStats{}) || err != want {
			t.Fatal(m, n, len(x), mode, opt, p != nil, z, err, want)
		}
	}
	const mode = MergeTrimTape
	var opt MergeSearchOptions
	bad(nil, 0, 1, mode, opt, ErrShape)
	bad(nil, 1, linearMax+1, mode, opt, ErrShape)
	bad(nil, 1, 1, mode, MergeSearchOptions{Gates: -1}, ErrShape)
	bad(nil, 1, 1, mode, MergeSearchOptions{Gates: linearMax + 1}, ErrShape)
	for _, wrong := range []MergeTapeMode{MergeBinaryTape, MergeRunTape, 255} {
		bad(nil, 1, 1, wrong, opt, ErrShape)
	}
	for _, x := range [][]MergeTerm{
		{{0, 0, 0}}, {{-1, 0, 1}}, {{0, 1, 1}}, {{0, 0, 1}, {0, 0, -3}},
	} {
		bad(x, 1, 1, mode, opt, ErrShape)
		bad(x, 1, 1, mode, MergeSearchOptions{Checks: 2}, ErrMergeLimit)
	}
	wide := []MergeTerm{{0, 2, 1}, {0, 0, 1}, {0, 3, 1}, {0, 1, 1}}
	bad(wide, 1, 4, mode, opt, ErrMergeTieWidth)
	opt = MergeSearchOptions{Checks: 9, ByRows: true}
	p, z, err := CompileMergeTie(wide, 1, 4, mode, opt)
	if err != nil || z != (MergeTieStats{Mode: mode, Nonempty: 4, Headers: 4, References: 4, Additions: 3}) ||
		p.Stats().Additions != 3 || p.TransposeStats().Additions != 0 {
		t.Fatal(z, err)
	}
	for i := range wide {
		wide[i].Row, wide[i].Col = wide[i].Col, wide[i].Row
	}
	bad(wide, 4, 1, mode, opt, ErrMergeTieWidth)

	// Two additions and two products (including a singleton). Three
	// active columns out of six. Checks = 3+6+6 + 9 + 4 = 28.
	x := []MergeTerm{{0, 4, 1}, {1, 0, 2}, {2, 5, -1}, {0, 0, 2}, {0, 2, 1}, {1, 2, 1}}
	opt = MergeSearchOptions{Gates: 4, Checks: 28}
	p, z, err = CompileMergeTie(x, 3, 6, mode, opt)
	want := MergeTieStats{Mode: mode, Active: 3, Nonempty: 3, Pairs: 2, Triples: 1,
		Additions: 2, FoldNamed: 1, Named: 0, References: 6, Headers: 3, Extra: 1, Splits: 4}
	if err != nil || z != want || p.Stats().Multiplies != 2 {
		t.Fatal(z, want, err)
	}
	bad(x, 3, 6, mode, MergeSearchOptions{Gates: 3, Checks: 28}, ErrMergeLimit)
	bad(x, 3, 6, mode, MergeSearchOptions{Gates: 4, Checks: 27}, ErrMergeLimit)

	// Long gaps count toward the linear term only.
	const d = 65537
	x = []MergeTerm{{0, 0, 1}, {0, d - 1, 1}, {2, d / 2, 1}}
	_, z, err = CompileMergeTie(x, 3, d, mode, MergeSearchOptions{Checks: 3 + d + 3 + 4 + 1})
	if err != nil || z.Active != 2 || z.Nonempty != 2 || z.Additions != 1 || z.Splits != 1 {
		t.Fatal(z, err)
	}
	// Even a maximally permissive Checks cannot bypass the table limit.
	x = make([]MergeTerm, 16386)
	for j := range x {
		x[j] = MergeTerm{j / 2, j, 1}
	}
	bad(x, len(x)/2, len(x), mode, MergeSearchOptions{Checks: ^uint64(0)}, ErrMergeLimit)
}

// Check the complete stream of local prices against literal restrictions
// of the distinct rows. Several coefficients at one position, long wings
// in both directions, and equal-position expirations exercise saturation
// at three without making the oracle assume any saturation rule.
func TestMergeTieRectanglePrices(t *testing.T) {
	const d = 10
	type row [d]int64
	rng := rand.New(rand.NewPCG(15171, 128))
	for trial := range 16 {
		var a []int64
		types := make(map[row]int)
		appendRow := func(b row, copies int) {
			for range copies {
				a = append(a, b[:]...)
				types[b]++
			}
		}
		for j := range d {
			if j == 4 || j == 5 {
				continue
			}
			for c, v := range []int64{1, -1, math.MinInt64, math.MaxInt64} {
				if c == 0 || trial&1 != 0 && (j == 0 || j == 9) || trial&2 != 0 && (j == 2 || j == 7) {
					b := row{4: -1, 5: 1}
					b[j] = v
					appendRow(b, 1+(trial+j+c)%3)
				}
			}
		}
		appendRow(row{4: -1, 5: 1}, trial/4)
		appendRow(row{0: 1, 2: -1, 9: 2}, 2)
		appendRow(row{0: 1, 2: -1, 6: 2}, 2)
		appendRow(row{1: 1, 7: 2}, 4)
		r := len(a) / d
		x, raw, m, n := tieTestInput(a, r, d, trial&1 != 0)
		opt := MergeSearchOptions{ByRows: trial&1 != 0}
		s, err := prepareMergeSearch(x, m, n, opt)
		if err != nil || s.k != d {
			t.Fatal(err)
		}
		idx := s.tiePairs(len(x) - r)
		delta := make([]tieScore, d*d)
		for h := 1; h < d; h++ {
			idx.advance(h, delta)
			for l := 0; l < h; l++ {
				for k := l + 1; k <= h; k++ {
					var got, want tieScore
					for i := l; i < d; i++ {
						for j := 0; j <= k; j++ {
							got = got.plus(delta[i*d+j])
						}
					}
					type demand struct{ reads, twice int }
					count := make(map[row]demand)
					for b, copies := range types {
						var z row
						left, right := 0, 0
						for j := l; j <= h; j++ {
							z[j] = b[j]
							if b[j] != 0 {
								if j < k {
									left++
								} else {
									right++
								}
							}
						}
						if left != 1 || right != 1 {
							continue
						}
						v := count[z]
						if b == z {
							v.reads += copies
						} else {
							v.reads++
							if copies == 2 {
								v.twice++
							}
						}
						count[z] = v
					}
					for _, v := range count {
						want.adds++
						want.extra -= v.twice // remove the precredited leaves
						if v.reads >= 2 {
							want.named++
							best := v.twice
							if v.reads == 2 {
								best = max(1, best)
							}
							want.extra += best
						}
					}
					if got != want {
						t.Fatal(trial, l, k, h, got, want)
					}
				}
			}
		}
		base, err := CompileMergeSparse(x, m, n, MergeOptions{Mode: MergeIntervals, ByRows: opt.ByRows})
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []MergeTapeMode{MergeFoldTape, MergeTrimTape} {
			p, z, err := CompileMergeTie(x, m, n, mode, opt)
			if err != nil || z.Additions != base.Stats().Additions {
				t.Fatal(trial, mode, z, err)
			}
			q, err := p.Tape(mode)
			if err != nil {
				t.Fatal(err)
			}
			y := q.Layout()
			if z.References != y.References || z.Headers != y.Headers || z.Named != y.Named ||
				z.Extra != y.Extra || y.Upper != y.Extra {
				t.Fatal(trial, mode, z, y)
			}
			checkArithmetic(t, raw, m, n, rng, q)
		}
	}
}
