package orbit

import (
	"strings"
	"testing"
)

// A deterministic matrix generator independent of the search RNG.
// Draw entries in column-major order, then store in row-major order.
func projectionCase(family string, trial, m, n, g int) []int64 {
	s := uint32(0x31415926) + uint32(trial)*0x9e3779b9
	draw := func(n uint32) int64 {
		s ^= s << 13
		s ^= s >> 17
		s ^= s << 5
		return int64(s % n)
	}
	sign := func() int64 { return 1 - 2*draw(2) }
	centers := make([]int64, 5*m)
	bias := make([]int64, g)
	useCenter := strings.HasPrefix(family, "shift") || family == "offset3"
	if useCenter {
		for i := range centers {
			centers[i] = draw(7) - 3
		}
	}
	a := make([]int64, m*n)
	for j := range n {
		var start int
		var pm int64
		if useCenter {
			start = int(draw(5)) * m
			pm = sign()
			for k := range bias {
				bias[k] = draw(9) - 4
			}
		}
		for i := range m {
			k := i*n + j
			switch family {
			case "binary":
				a[k] = draw(2)
			case "trit":
				a[k] = draw(3) - 1
			case "sign":
				a[k] = sign()
			case "sparse":
				if draw(4) == 0 {
					a[k] = sign()
				}
			case "wide":
				a[k] = draw(65536) - 32768
			case "even":
				a[k] = 2 * (draw(5) - 2)
			case "pair":
				if j%2 == 0 {
					a[k] = draw(16) - 8
				} else {
					a[k] = a[k-1] + draw(3) - 1
				}
			case "walk":
				if j > 0 {
					a[k] = a[k-1]
				}
				if draw(9) == 0 {
					a[k] += sign()
				}
			case "shift", "shift3", "offset3":
				a[k] = pm*centers[start+i] + bias[i%g]
				if family == "offset3" {
					if draw(12) == 0 {
						a[k] += 2 * sign()
					}
				} else if draw(5) == 0 {
					a[k] += sign()
				}
			default:
				panic("unknown projection test case")
			}
		}
	}
	return a
}

// Both controls use the same budget recycling as CompileUnitProjection.
// Neither masks the deciding row. The first keeps the old sort, while
// the second keeps the two-key representation and its independent order.
func projectionControl(t *testing.T, a []int64, m, n int, labels []int, g int, seed uint64, paired bool) int {
	t.Helper()
	w, err := prepare(a, m, n, labels, g, Options{Objective: Arithmetic, Search: Refit, Seed: seed, Passes: 2})
	if err != nil {
		t.Fatal(err)
	}
	q := newUnitProjector(w)
	frame, extra := unitProjectionSources(seed)
	tree := q.star()
	for range w.opt.Passes {
		w.normalize(frame)
		if paired {
			extra.Uint64() // Reserve the draw used by the orientation mask.
			q.shuffle(extra)
			q.refine()
		} else {
			cols := w.cols[:n]
			for i := range cols {
				cols[i] = i + 1
			}
			for j := len(w.order) - 1; j >= 0; j-- {
				for _, v := range cols {
					w.keys[v] = uint64(w.value(w.order[j], v))
				}
				w.sort(cols)
			}
		}
		tree = q.augment(tree)
	}
	if w.visits != uint64(3*n) {
		t.Fatal("control budget", w.visits)
	}
	return projectionTreePrice(tree)
}

func TestUnitProjectionComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("352 matrices with complete unit-price graphs")
	}
	const m, n, trials = 24, 48, 32
	t.Log("family,exact,refit,reuse,paired,projected,win,loss,mean_refit_ratio,mean_projection_ratio,keys,filled")
	for _, tc := range []struct {
		family  string
		optimum int
	}{
		{"binary", 11688}, {"trit", 21139}, {"sign", 20908},
		{"sparse", 8856}, {"wide", 73502}, {"even", 44907},
		{"pair", 39651}, {"shift", 16126}, {"walk", 5551},
		{"shift3", 19761}, {"offset3", 17892},
	} {
		g := 1
		var labels []int
		if strings.HasSuffix(tc.family, "3") {
			g = 3
			for i := range m {
				labels = append(labels, i%g)
			}
		}
		var total [5]int
		var wins, losses int
		var keys, filled uint64
		var refRatio, projRatio float64
		for trial := range trials {
			a := projectionCase(tc.family, trial, m, n, g)
			seed := uint64(810031 + 97*trial)
			var price [5]int
			for i, search := range []Search{Exact, Refit} {
				p, err := CompileUnits(a, m, n, labels, g, UnitOptions{Search: search, Seed: seed})
				if err != nil {
					t.Fatal(tc, trial, err)
				}
				mul, add := p.Operations()
				price[i] = mul + add
			}
			price[2] = projectionControl(t, a, m, n, labels, g, seed, false)
			price[3] = projectionControl(t, a, m, n, labels, g, seed, true)
			p, stats, err := CompileUnitProjection(a, m, n, labels, g, UnitProjectionOptions{Passes: 2, Seed: seed})
			if err != nil || stats.Candidates != 3*n {
				t.Fatal(tc, trial, stats, err)
			}
			mul, add := p.Operations()
			price[4] = mul + add
			if price[4] != stats.Price || price[0] == 0 {
				t.Fatal(tc, trial, stats, price)
			}
			for j, v := range price {
				if v < price[0] {
					t.Fatal(tc, trial, price)
				}
				total[j] += v
			}
			refRatio += float64(price[1]) / float64(price[0])
			projRatio += float64(price[4]) / float64(price[0])
			keys += stats.Keys
			filled += stats.Filled
			if price[4] < price[1] {
				wins++
			} else if price[4] > price[1] {
				losses++
			}
		}
		if total[0] != tc.optimum {
			t.Fatal(tc, total)
		}
		t.Logf("%s,%d,%d,%d,%d,%d,%d,%d,%.5f,%.5f,%d,%d", tc.family, total[0], total[1], total[2], total[3], total[4],
			wins, losses, refRatio/trials, projRatio/trials, keys, filled)
	}
}
