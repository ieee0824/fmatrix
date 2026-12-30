package main

import (
	"fmt"
	"slices"

	"fmatrix/factorgrid"
	"fmatrix/internal/matrixcases"
	"fmatrix/internal/traincontrol"
)

// The control returns physical split points. Rebuild the full binary
// expression on physical rows, with neither activity bitmaps nor prefix
// events. Count a restriction once, keeping its first representative.
// This independent replay is deliberately limited to small cases.
func replay(c example, x []int64, cuts []int, fee uint32) ([]int64, int, uint64, error) {
	if c.d > 64 || len(cuts) != c.d*c.d {
		return nil, 0, 0, fmt.Errorf("bad control dimensions")
	}
	var cost uint64
	var gates int
	var visit func(int, int) ([]int64, error)
	visit = func(l, r int) ([]int64, error) {
		if r == l+1 {
			v := make([]int64, c.m*c.n)
			for i := range c.m {
				for h := range c.n {
					v[i*c.n+h] = c.a[i*c.d+l] * x[l*c.n+h]
				}
			}
			return v, nil
		}
		t := cuts[l*c.d+r-1]
		if t <= l || t >= r {
			return nil, fmt.Errorf("control cut %d outside [%d,%d)", t, l, r)
		}
		left, err := visit(l, t)
		if err != nil {
			return nil, err
		}
		right, err := visit(t, r)
		if err != nil {
			return nil, err
		}
		seen := make(map[[64]int64]bool)
		for i := range c.m {
			var key [64]int64
			var sign int64
			var a, b bool
			for j := l; j < r; j++ {
				z := c.a[i*c.d+j]
				if z == 0 {
					continue
				}
				if j < t {
					a = true
				} else {
					b = true
				}
				if sign == 0 && z != -z {
					sign = z
				}
				key[j] = z
			}
			if sign < 0 {
				for j := l; j < r; j++ {
					key[j] = -key[j]
				}
			}
			charge := a && b && !seen[key]
			if charge {
				seen[key] = true
				gates++
				cost += uint64(fee)
			}
			for h := i * c.n; h < (i+1)*c.n; h++ {
				u, v := left[h], right[h]
				if charge {
					if u != 0 {
						cost++
					}
					if v != 0 {
						cost++
					}
					if u != 0 && v != 0 {
						cost++
					}
				}
				left[h] = u + v
			}
		}
		return left, nil
	}
	y, err := visit(0, c.d)
	return y, gates, cost, err
}

type row struct {
	method, chosen string
	pairs          int
	train, future  uint64
	stats          *factorgrid.MergeTrainStats
}

type report struct {
	opt, newOpt uint64
	rows        []row
}

func control(c example, x, y []int64, fee uint32) (uint64, []int, int, error) {
	best, cuts, err := traincontrol.Exact(c.a, c.m, c.d, x, c.n, fee)
	if err != nil {
		return 0, nil, 0, err
	}
	v, gates, price, err := replay(c, x, cuts, fee)
	if err != nil {
		return 0, nil, 0, err
	}
	if !slices.Equal(v, y) || price != best {
		return 0, nil, 0, fmt.Errorf("control replay price %d, expected %d, product agrees %t", price, best, slices.Equal(v, y))
	}
	return best, cuts, gates, nil
}

// Reuse one worker on both batches and overwrite a deliberately
// different value in every output cell. Static gates count once per
// batch. Runtime Pairs counts active recipients and is not this fee.
func run(c example, p *factorgrid.MergeFlow, fee uint32, train, future []int64) (row, factorgrid.MergeFlowStats, error) {
	w := p.NewWorker()
	y := make([]int64, len(train))
	r := row{pairs: p.Layout().Pairs}
	var first factorgrid.MergeFlowStats
	for k, x := range [][]int64{c.train, c.future} {
		want := train
		if k == 1 {
			want = future
		}
		for i, v := range want {
			y[i] = ^v
		}
		s, err := w.Mul(y, x, c.n, factorgrid.FlowReady)
		if err != nil {
			return row{}, first, err
		}
		if !slices.Equal(y, want) {
			return row{}, first, fmt.Errorf("product mismatch in batch %d", k)
		}
		cost := s.Edges + s.Adds + uint64(fee)*uint64(r.pairs)
		if k == 0 {
			r.train = cost
			first = s
		} else {
			r.future = cost
		}
	}
	return r, first, nil
}

type trial struct {
	name   string
	mode   factorgrid.MergeTrainMode
	passes int
}

var trials = []trial{
	{"exact", factorgrid.TrainExact, 0},
	{"auto", factorgrid.TrainAuto, 0},
	{"capped", factorgrid.TrainAuto, 0},
	{"upper", factorgrid.TrainBounds, 0},
	{"linear", factorgrid.TrainLinear, 0},
	{"runs", factorgrid.TrainRuns, 0},
	{"upper1", factorgrid.TrainBounds, 1},
	{"upper3", factorgrid.TrainBounds, 3},
	{"runs1", factorgrid.TrainRuns, 1},
	{"runs3", factorgrid.TrainRuns, 3},
}

func audit(c example, fee uint32) (report, error) {
	var out report
	y := matrixcases.Product(c.a, c.train, c.m, c.d, c.n)
	z := matrixcases.Product(c.a, c.future, c.m, c.d, c.n)
	opt, cuts, pairs, err := control(c, c.train, y, fee)
	if err != nil {
		return out, err
	}
	newOpt, _, _, err := control(c, c.future, z, fee)
	if err != nil {
		return out, err
	}
	out.opt, out.newOpt = opt, newOpt
	newY, newPairs, newPrice, err := replay(c, c.future, cuts, fee)
	if err != nil {
		return out, err
	}
	if !slices.Equal(newY, z) || newPairs != pairs || newPrice < newOpt {
		return out, fmt.Errorf("trained control failed on new batch")
	}
	out.rows = append(out.rows, row{"bits", "", pairs, opt, newPrice, nil})

	for _, base := range []struct {
		name string
		mode factorgrid.MergeMode
	}{{"balanced", factorgrid.MergeBalanced}, {"prefix", factorgrid.MergePrefix}} {
		p, err := factorgrid.CompileMergeFlow(c.a, c.m, c.d, base.mode)
		if err != nil {
			return out, err
		}
		r, _, err := run(c, p, fee, y, z)
		if err != nil {
			return out, fmt.Errorf("%s: %w", base.name, err)
		}
		if r.train < opt || r.future < newOpt {
			return out, fmt.Errorf("%s below control cost", base.name)
		}
		r.method = base.name
		out.rows = append(out.rows, r)
	}

	var exact factorgrid.MergeTrainStats
	last := make(map[factorgrid.MergeTrainMode]row)
	for _, test := range trials {
		o := factorgrid.MergeTrainOptions{Mode: test.mode, Static: fee, Recheck: test.passes}
		if test.name == "capped" {
			// Deliberately leave room for the common sweep alone.
			// This probes dispatch, not a cheap way of predicting a cap.
			o.Checks = exact.Checks - exact.Corrections
		}
		p, s, err := factorgrid.CompileMergeTrain(c.a, c.m, c.d, c.train, c.n, o)
		if err != nil {
			return out, fmt.Errorf("%s: %w", test.name, err)
		}
		if test.name == "exact" {
			exact = s
		}
		wantMode := test.mode
		if test.mode == factorgrid.TrainAuto {
			wantMode = factorgrid.TrainExact
			if test.name == "capped" && exact.Corrections > 0 {
				wantMode = factorgrid.TrainRuns
			}
		}
		if s.Mode != wantMode || (o.Checks != 0 && s.Checks > o.Checks) {
			return out, fmt.Errorf("%s unexpected budget or mode", test.name)
		}
		r, v, err := run(c, p, fee, y, z)
		if err != nil {
			return out, fmt.Errorf("%s: %w", test.name, err)
		}
		r.method = test.name
		r.chosen = [...]string{"auto", "exact", "upper", "linear", "runs"}[s.Mode]
		r.stats = &s
		if r.pairs != s.Pairs || s.Edges != v.Edges || s.Adds != v.Adds || s.Cancelled != v.Cancelled || r.train != s.Price {
			return out, fmt.Errorf("%s replay differs from compile report", test.name)
		}
		// These examples are small enough for multiplication by six.
		// Compare both optima to actual prices, but certify only train.
		if s.Lower > opt || opt > r.train || r.train > s.Upper || 5*s.Upper > 6*s.Lower ||
			r.future < newOpt || s.Mode == factorgrid.TrainExact && (s.Lower != opt || s.Upper != opt) {
			return out, fmt.Errorf("%s bad certificate [%d,%d], achieved %d, optimum %d, new %d/%d",
				test.name, s.Lower, s.Upper, r.train, opt, r.future, newOpt)
		}
		if test.passes > 0 && s.Active > 0 {
			prev := last[s.Mode]
			if s.Rechecks < 1 || s.Rechecks > min(s.Active, test.passes) || s.Price != s.Upper || s.Price > s.BestSingle ||
				s.Price > prev.train || prev.stats.Rechecks > 0 && s.Lower < prev.stats.Lower {
				return out, fmt.Errorf("%s unexpected recheck", test.name)
			}
		}
		last[s.Mode] = r
		out.rows = append(out.rows, r)
	}
	return out, nil
}
