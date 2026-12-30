// Command packcheck writes the exact costs of small set partitions to CSV.
//
// Independent exhaustive reference for the fixed six-item packing witnesses
// and the three crossing examples. No dense matrix and no project imports.
// Capacity counts value words, including scratch, but excludes control,
// physical endpoints, and final output. The six-item witnesses also pass
// a second check with control words for the maximum active nonidentity degree.
package main

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
)

type want struct {
	count      int
	add, order string // optimum and its unique restricted-growth string
}

type example struct {
	name                          string
	k, h, r                       int
	deg                           []int
	cap                           string
	items                         []int // present only for the 3-partition witnesses
	B                             int
	yes                           bool
	budget                        string
	fit                           [3]want // unrestricted groups, noncrossing, contiguous in support order
	uncapped, worstTwo, bestThree string
}

var examples = []example{
	{
		name: "cross-12-6-5", k: 12, h: 6, r: 5,
		deg: []int{1, 2, 3, 4, 5}, cap: "877",
		fit:      [3]want{{22, "25339", "01001"}, {18, "26907", "00112"}, {6, "26907", "00112"}},
		uncapped: "15854", worstTwo: "26879", bestThree: "24205",
	},
	{
		name: "cross-12-6-6", k: 12, h: 6, r: 6,
		deg: []int{1, 2, 3, 4, 5}, cap: "877",
		fit:      [3]want{{22, "32267", "01001"}, {18, "35907", "00112"}, {6, "35907", "00112"}},
		uncapped: "19681", worstTwo: "33779", bestThree: "32435",
	},
	{
		name: "cross-26-13-12", k: 26, h: 13, r: 12,
		deg: []int{0, 5, 11, 12}, cap: "9764982",
		fit:      [3]want{{6, "706896818", "0101"}, {5, "720001574", "0121"}, {2, "752748130", "0012"}},
		uncapped: "491983769", worstTwo: "706896818", bestThree: "627171374",
	},
	{
		name: "a18-yes", k: 36, h: 18, r: 18,
		deg: []int{10, 14, 15, 16, 17, 18}, cap: "18700000000",
		items: []int{10, 13, 13, 13, 14, 15}, B: 39, yes: true,
		fit:      [3]want{{121, "1578831309082", "000112"}, {81, "1578831309082", "000112"}, {18, "1578831309082", "000112"}},
		uncapped: "1059733569846", worstTwo: "1874935307018", bestThree: "1351093176848",
	},
	{
		name: "a18-no", k: 36, h: 18, r: 18,
		deg: []int{12, 13, 15, 16, 17, 18}, cap: "18700000000",
		items: []int{10, 12, 12, 14, 14, 16}, B: 39,
		fit:      [3]want{{116, "1570950962038", "000112"}, {76, "1570950962038", "000112"}, {18, "1570950962038", "000112"}},
		uncapped: "1051853222802", worstTwo: "1950305195852", bestThree: "1343212829804",
	},
	{
		name: "a27-yes", k: 54, h: 27, r: 27,
		deg: []int{16, 21, 23, 24, 25, 26}, cap: "3717000000000000",
		items: []int{7, 9, 9, 9, 10, 10}, B: 27, yes: true, budget: "747000000000000000",
		fit:      [3]want{{121, "746501001693449145", "011100"}, {81, "746501001693449145", "011100"}, {18, "771490217812042127", "000112"}},
		uncapped: "428545949277002761", worstTwo: "787986150291092123", bestThree: "706761675035196259",
	},
	{
		name: "a27-no", k: 54, h: 27, r: 27,
		deg: []int{20, 21, 22, 24, 25, 26}, cap: "3717000000000000",
		items: []int{7, 7, 7, 9, 12, 12}, B: 27, budget: "747000000000000000",
		fit:      [3]want{{116, "748019540149968480", "000112"}, {76, "748019540149968480", "000112"}, {18, "748019540149968480", "000112"}},
		uncapped: "416090345163438328", worstTwo: "789267554131711550", bestThree: "694306070921631826",
	},
	{
		name: "a45-yes", k: 90, h: 45, r: 45,
		deg: []int{24, 38, 40, 41, 42, 43}, cap: "210490000000000000000000000",
		items: []int{9, 11, 12, 12, 13, 13}, B: 35, yes: true, budget: "89000000000000000000000000000",
		fit:      [3]want{{121, "83726316236143048482729763393", "011100"}, {81, "83726316236143048482729763393", "011100"}, {18, "95595057085240537560078659179", "000112"}},
		uncapped: "48568335901489389175440543907", worstTwo: "88907314156745494944592783211", bestThree: "89795193803511941522800932767",
	},
	{
		name: "a45-no", k: 90, h: 45, r: 45,
		deg: []int{26, 39, 40, 41, 42, 43}, cap: "210490000000000000000000000",
		items: []int{9, 12, 12, 12, 12, 13}, B: 35, budget: "89000000000000000000000000000",
		fit:      [3]want{{116, "95019508216275258473051412521", "000112"}, {76, "95019508216275258473051412521", "000112"}, {16, "95019508216275258473051412521", "000112"}},
		uncapped: "47992787032524110088413297249", worstTwo: "86862451285731598790931531261", bestThree: "89219644934546662435773686109",
	},
}

func check(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Sprintf("packcheck: "+format, args...))
	}
}

func number(s string) *big.Int {
	n, ok := new(big.Int).SetString(s, 10)
	check(ok, "invalid integer %q", s)
	return n
}

func join(x []int, sep string) string {
	s := make([]string, len(x))
	for i, v := range x {
		s[i] = strconv.Itoa(v)
	}
	return strings.Join(s, sep)
}

type group struct {
	words, charge big.Int
	degrees       []int
}

func groups(e example, cap *big.Int) ([]group, *big.Int) {
	n := len(e.deg)
	check(e.k == 2*e.h && e.r <= e.h && n >= 4 && n <= 6, "%s: shape", e.name)
	for i, d := range e.deg {
		check(d >= 0 && d <= e.r && (i == 0 || e.deg[i-1] < d), "%s: degrees", e.name)
	}
	packing := len(e.items) != 0
	if packing {
		check(len(e.items) == n && n == 6, "%s: expected six items", e.name)
		sum := 0
		for i, b := range e.items {
			check(4*b > e.B && 2*b < e.B && (i == 0 || e.items[i-1] <= b), "%s: item %d", e.name, i)
			sum += b
		}
		check(sum == 2*e.B, "%s: item sum", e.name)
	}

	// C[n][d] = binomial(n,d). No table indexed by actual subsets of [k].
	C := make([][]big.Int, e.k+1)
	for i := range C {
		C[i] = make([]big.Int, e.h+1)
		for j := 0; j <= e.h && j <= i; j++ {
			C[i][j].Binomial(int64(i), int64(j))
		}
	}
	g := make([]group, 1<<n)
	for mask := range g {
		x := &g[mask]
		sum := 0
		for j, d := range e.deg {
			if mask&(1<<j) == 0 {
				continue
			}
			if packing {
				sum += e.items[j]
			}
			x.degrees = append(x.degrees, d)
			x.words.Add(&x.words, &C[e.k][d])
			x.charge.Add(&x.charge, &C[e.k][d])
		}
		// Scratch between successive selected degrees d and next, ending at h.
		for j, d := range x.degrees {
			if d == 0 {
				continue
			}
			next := e.h
			if j+1 < len(x.degrees) {
				next = x.degrees[j+1]
			}
			for gap := 2; gap <= next-d; gap++ {
				x.words.Add(&x.words, &C[e.k-gap][d-1])
			}
		}
		if packing {
			// Check both versions on all 64 subsets, including the empty one.
			control := 0
			for _, d := range x.degrees {
				if d > 0 && d < e.h {
					control = 3*(e.h+1) + 2*(d+1)
				}
			}
			total := new(big.Int).Add(&x.words, big.NewInt(int64(control)))
			fit := sum <= e.B
			check((x.words.Cmp(cap) <= 0) == fit && (total.Cmp(cap) <= 0) == fit,
				"%s: mask %b, item sum %d, values %s, with control %s", e.name, mask, sum, &x.words, total)
		}
	}

	// Both transform legs count, even when r == h. Each interval [t,q]
	// contributes once per group that hits it. Compute the defining sum
	// directly, without using differences of precomputed cumulative costs.
	for _, a := range []int{e.r, e.h} {
		for q := 0; q < a; q++ {
			for t := 0; t <= q; t++ {
				hit := 0
				for i, d := range e.deg {
					if t <= d && d <= q {
						hit |= 1 << i
					}
				}
				if hit == 0 {
					continue
				}
				var weight, term big.Int
				for z := a - q + t; z < e.k-q+t; z++ {
					term.Mul(&C[e.k-1-z][q-t], &C[z][t])
					weight.Add(&weight, &term)
				}
				for m := range g {
					if m&hit != 0 {
						g[m].charge.Add(&g[m].charge, &weight)
					}
				}
			}
		}
	}
	return g, new(big.Int).Set(&C[e.k][e.r])
}

// Enumerate all unlabeled set partitions as restricted-growth strings.
// A new group is assigned exactly the next unused number.
func enumerate(n int, visit func([]int, int)) {
	v := make([]int, n)
	var walk func(int, int)
	walk = func(i, used int) {
		if i == n {
			visit(v, used)
			return
		}
		for j := 0; j < used; j++ {
			v[i] = j
			walk(i+1, used)
		}
		v[i] = used
		walk(i+1, used+1)
	}
	walk(0, 0)
}

// Highest admissible restriction: 0 arbitrary, 1 forbids ABAB, 2 forbids
// ABA (consecutive in sorted support order, not necessarily in degree).
func level(v []int) int {
	ans := 2
	for i, a := range v {
		for j := i + 1; j < len(v); j++ {
			if v[j] == a {
				continue
			}
			for k := j + 1; k < len(v); k++ {
				if v[k] != a {
					continue
				}
				ans = 1
				for l := k + 1; l < len(v); l++ {
					if v[l] == v[j] {
						return 0
					}
				}
			}
		}
	}
	return ans
}

type plan struct {
	add, peak     *big.Int
	order, groups string
}

type stats struct {
	count, ties int
	lo, hi      *plan
}

func (s *stats) put(p *plan) {
	s.count++
	if s.lo == nil || p.add.Cmp(s.lo.add) < 0 {
		s.lo, s.ties = p, 1
	} else if p.add.Cmp(s.lo.add) == 0 {
		s.ties++
	}
	if s.hi == nil || p.add.Cmp(s.hi.add) > 0 {
		s.hi = p
	}
}

// Indices: capacity off/on, restriction strength, passes (0 = all).
type results [2][3][7]stats

func solve(e example) *results {
	cap := number(e.cap)
	g, output := groups(e, cap)
	res := new(results)
	enumerate(len(e.deg), func(code []int, passes int) {
		masks := make([]int, passes)
		for i, b := range code {
			masks[b] |= 1 << i
		}
		// Shared output accumulator: subtract binomial(k,r) exactly once.
		// Additions only, with every active coefficient equal to one.
		p := &plan{add: new(big.Int).Neg(output), peak: new(big.Int), order: join(code, "")}
		names := make([]string, passes)
		for i, m := range masks {
			p.add.Add(p.add, &g[m].charge)
			if p.peak.Cmp(&g[m].words) < 0 {
				p.peak.Set(&g[m].words)
			}
			names[i] = join(g[m].degrees, "+")
		}
		p.groups = strings.Join(names, "|")
		last := level(code)
		for mode := 0; mode <= 1; mode++ {
			if mode == 1 && p.peak.Cmp(cap) > 0 {
				continue
			}
			for rule := 0; rule <= last; rule++ {
				res[mode][rule][passes].put(p)
				res[mode][rule][0].put(p)
			}
		}
	})
	return res
}

func verify(e example, x *results) {
	n := len(e.deg)
	// Bell, Catalan and 2^(n-1), in that order.
	totals := map[int][3]int{4: {15, 14, 8}, 5: {52, 42, 16}, 6: {203, 132, 32}}
	byPasses := map[int][]int{
		4: {1, 7, 6, 1},
		5: {1, 15, 25, 10, 1},
		6: {1, 31, 90, 65, 15, 1},
	}
	for i, want := range byPasses[n] {
		check(x[0][0][i+1].count == want, "%s: count for %d passes", e.name, i+1)
	}
	for rule, w := range e.fit {
		all, fit := x[0][rule][0], x[1][rule][0]
		check(all.count == totals[n][rule] && all.lo.add.String() == e.uncapped,
			"%s: unexpected uncapped result for restriction %d", e.name, rule)
		check(fit.count == w.count && fit.ties == 1, "%s: restriction %d, count %d, ties %d",
			e.name, rule, fit.count, fit.ties)
		check(fit.lo.add.String() == w.add && fit.lo.order == w.order,
			"%s: restriction %d, minimum %s at %s", e.name, rule, fit.lo.add, fit.lo.order)
	}
	check(x[0][0][2].hi.add.String() == e.worstTwo && x[0][0][3].lo.add.String() == e.bestThree,
		"%s: unbounded two/three pass extrema", e.name)
	fit := &x[1][0]
	check(fit[1].count == 0, "%s: expected one pass to exceed capacity", e.name)
	if len(e.items) == 0 {
		check(fit[2].count == 1 && x[1][1][2].count == 0 && fit[0].lo.peak.String() == e.cap,
			"%s: crossing witness", e.name)
		return
	}

	two, three := 0, 45
	if e.yes {
		two, three = 1, 48
	}
	check(fit[2].count == two && fit[3].count == three, "%s: feasible two/three pass counts", e.name)
	if e.yes {
		check(fit[2].lo.order == "011100", "%s: unexpected feasible two-pass split", e.name)
	}
	if e.h == 18 {
		if e.yes {
			check(fit[2].lo.add.Cmp(fit[3].lo.add) > 0, "%s: three passes should be cheaper", e.name)
		}
		return
	}
	budget := number(e.budget)
	check((fit[0].lo.add.Cmp(budget) <= 0) == e.yes, "%s: wrong decision", e.name)
	for mode := 0; mode < 2; mode++ {
		// At h=27 only feasible partitions separate. At h=45 even
		// partitions that violate capacity obey the strict cost gap.
		if e.h == 27 && mode == 0 {
			continue
		}
		p := &x[mode][0]
		check(p[2].count == 0 || p[2].hi.add.Cmp(budget) < 0, "%s: two-pass bound", e.name)
		for i := 3; i <= n; i++ {
			check(p[i].count > 0 && p[i].lo.add.Cmp(budget) > 0, "%s: %d-pass bound", e.name, i)
		}
	}
}

func records(e example, x *results) [][]string {
	var rows [][]string
	B := ""
	if len(e.items) != 0 {
		B = strconv.Itoa(e.B)
	}
	for mode, capacity := range []string{"none", "values"} {
		for rule, restriction := range []string{"any", "noncrossing", "contiguous"} {
			for i := 0; i <= len(e.deg); i++ {
				s := x[mode][rule][i]
				passes := strconv.Itoa(i)
				if i == 0 {
					passes = "all"
				}
				row := []string{e.name, strconv.Itoa(e.k), strconv.Itoa(e.h), strconv.Itoa(e.r),
					join(e.deg, " "), join(e.items, " "), B, e.cap, e.budget, capacity,
					restriction, passes, strconv.Itoa(s.count)}
				var values [6]string
				if s.count != 0 {
					values = [6]string{s.lo.add.String(), strconv.Itoa(s.ties), s.lo.peak.String(),
						s.lo.groups, s.hi.add.String(), s.hi.groups}
				}
				rows = append(rows, append(row, values[:]...))
			}
		}
	}
	return rows
}

func report() [][]string {
	rows := [][]string{{"case", "k", "h", "r", "degrees", "items", "B", "value_capacity",
		"addition_budget", "capacity_mode", "restriction", "passes", "partitions",
		"min_additions", "min_ties", "peak_at_min", "min_groups", "max_additions", "max_groups"}}
	for _, e := range examples {
		x := solve(e)
		verify(e, x)
		rows = append(rows, records(e, x)...)
	}
	check(len(rows) == 355, "unexpected CSV row count %d", len(rows))
	return rows
}

func main() {
	err := csv.NewWriter(os.Stdout).WriteAll(report())
	check(err == nil, "writing CSV: %v", err)
}
