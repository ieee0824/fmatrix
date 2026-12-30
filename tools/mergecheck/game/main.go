// Command game certifies the worst addition ratio for small physical trees.
//
//	go run ./tools/mergecheck/game
//	go run ./tools/mergecheck/game -mixed -all
//
// The default CSV shows one maximizing source tree per tier width. All
// source trees have their two witnesses verified before the schedule is
// compared to factorgrid. -all emits those individual certificates too,
// in place of the summary. -mixed adds distinct mixed-width schedules.
//
// Trees are numbered from zero by increasing root cut, then recursively
// by left tree and right tree, right index varying fastest. Comparison
// tree indices are local to the filtered list in that same order.
// Source cuts are one-based. Both sparse vectors are index:mass pairs.
// Divide their entries by strategy_mass, and raw_bound by strategy_mass
// for the game value. ratio_num/ratio_den is its reduced form.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"os"
	"strconv"
	"strings"

	"fmatrix/factorgrid"
)

const maxActive = 9

type tree struct {
	// Bit k-1 denotes cut k between leaves k-1 and k. inside[s-1]
	// is the open interval of the node split at s. above is its
	// transpose, so both masks include the cut itself.
	inside [maxActive - 1]uint16
	above  [maxActive - 1]uint16
}

func interior(lo, hi int) uint16 {
	return (1 << (hi - 1)) - (1 << lo)
}

func trees(lo, hi int) []tree {
	if hi-lo == 1 {
		return []tree{{}}
	}
	var out []tree
	for k := lo + 1; k < hi; k++ {
		left, right := trees(lo, k), trees(k, hi)
		for _, a := range left {
			for _, b := range right {
				v := a
				for j := k; j < hi-1; j++ {
					v.inside[j] = b.inside[j]
					v.above[j] = b.above[j]
				}
				v.inside[k-1] = interior(lo, hi)
				for j := lo; j < hi-1; j++ {
					v.above[j] |= 1 << (k - 1)
				}
				out = append(out, v)
			}
		}
	}
	return out
}

// A binary refinement contains every nonsingleton prescribed interval.
// Generating physical trees first keeps this code independent of the
// marked-block compression and the exposure recurrences in factorgrid.
func comparisons(all []tree, d int, widths []int) []tree {
	bounds := make([]int, d+1)
	for i := range bounds {
		bounds[i] = i
	}
	var required []uint16
	for _, width := range widths {
		if width < 2 || len(bounds) <= 2 {
			panic("invalid checker schedule")
		}
		next := []int{0}
		for j := 0; j < len(bounds)-1; j += width {
			a, b := bounds[j], bounds[min(j+width, len(bounds)-1)]
			next = append(next, b)
			if b-a > 1 && b-a < d {
				required = append(required, interior(a, b))
			}
		}
		bounds = next
	}
	if len(bounds) != 2 {
		panic("incomplete checker schedule")
	}
	var out []tree
candidate:
	for _, w := range all {
		for _, mask := range required {
			found := false
			for _, interval := range w.inside[:d-1] {
				if mask == interval {
					found = true
					break
				}
			}
			if !found {
				continue candidate
			}
		}
		out = append(out, w)
	}
	return out
}

func payoffs(A []row, source tree, allowed []tree, n int) {
	for i, w := range allowed {
		for v := range n {
			A[i][v] = int64(bits.OnesCount16(source.inside[v] & w.above[v]))
		}
	}
}

type plan struct {
	width  int // zero for a genuinely mixed schedule
	levels []int
}

// Each terminal choice >= remaining arity is equivalent to that arity.
// In the tier cases retain the actual requested width, even at the end.
func schedules(d int, mixed bool) []plan {
	var out []plan
	for b := 2; b <= d; b++ {
		var levels []int
		for m := d; m > 1; m = 1 + (m-1)/b {
			levels = append(levels, b)
		}
		out = append(out, plan{b, levels})
	}
	if mixed {
		var visit func(int, []int)
		visit = func(m int, prefix []int) {
			if m == 1 {
				first, rest := prefix[0], d
				same := true
				for _, v := range prefix {
					same = same && v == min(first, rest)
					rest = 1 + (rest-1)/v
				}
				if !same {
					out = append(out, plan{0, append([]int(nil), prefix...)})
				}
				return
			}
			for b := 2; b <= m; b++ {
				visit(1+(m-1)/b, append(prefix, b))
			}
		}
		visit(d, nil)
	}
	return out
}

type result struct {
	index int
	mass  int64
	proof
}

func (r result) reduced() (int64, int64) {
	a, b := r.bound, r.mass
	for b > 0 {
		a, b = b, a%b
	}
	return r.bound / a, r.mass / a
}

func (r result) compare(num, den uint64, err error) error {
	if err != nil {
		return err
	}
	a, b := r.reduced()
	x, y := bits.Mul64(num, uint64(b))
	u, v := bits.Mul64(den, uint64(a))
	if den == 0 || x != u || y != v {
		return fmt.Errorf("physical game %d/%d, formula %d/%d", a, b, num, den)
	}
	return nil
}

func certify(all, allowed []tree, d int, p plan, emit func(result) error) (result, error) {
	var best result
	A := make([]row, len(allowed))
	for i, source := range all {
		payoffs(A, source, allowed, d-1)
		cert := solve(A, d-1)
		mass, err := verify(A, d-1, cert)
		if err != nil {
			return best, fmt.Errorf("source %d: %w", i, err)
		}
		r := result{i, mass, cert}
		// bound < 2^30, mass < 8*2^30, hence products < 2^63.
		if i == 0 || r.bound*best.mass > best.bound*r.mass {
			best = r
		}
		if emit != nil {
			if err := emit(r); err != nil {
				return best, err
			}
		}
	}
	if err := best.compare(factorgrid.MergeScheduleWorstRatio(d, p.levels)); err != nil {
		return best, fmt.Errorf("schedule: %w", err)
	}
	if p.width != 0 {
		if err := best.compare(factorgrid.MergeTierWorstRatio(d, p.width)); err != nil {
			return best, fmt.Errorf("tier: %w", err)
		}
	}
	return best, nil
}

func sparse(a []int64, base int) string {
	var words []string
	for i, v := range a {
		if v != 0 {
			words = append(words, fmt.Sprintf("%d:%d", i+base, v))
		}
	}
	return strings.Join(words, " ")
}

func run(w io.Writer, limit int, mixed, each bool) error {
	if limit < 2 || limit > maxActive {
		return fmt.Errorf("max-active must be in 2..%d", maxActive)
	}
	c := csv.NewWriter(w)
	if err := c.Write([]string{
		"active", "tier_width", "widths", "sources", "comparisons", "source_id",
		"ratio_num", "ratio_den", "raw_bound", "strategy_mass", "cut_mass", "comparison_mass",
	}); err != nil {
		return err
	}
	for d := 2; d <= limit; d++ {
		all := trees(0, d)
		for _, p := range schedules(d, mixed) {
			allowed := comparisons(all, d, p.levels)
			emit := func(r result) error {
				a, b := r.reduced()
				return c.Write([]string{
					strconv.Itoa(d), strconv.Itoa(p.width), fmt.Sprint(p.levels),
					strconv.Itoa(len(all)), strconv.Itoa(len(allowed)), strconv.Itoa(r.index),
					strconv.FormatInt(a, 10), strconv.FormatInt(b, 10),
					strconv.FormatInt(r.bound, 10), strconv.FormatInt(r.mass, 10),
					sparse(r.x[:d-1], 1), sparse(r.y, 0),
				})
			}
			var sink func(result) error
			if each {
				sink = emit
			}
			best, err := certify(all, allowed, d, p, sink)
			if err != nil {
				return fmt.Errorf("active=%d widths=%v: %w", d, p.levels, err)
			}
			if !each {
				if err := emit(best); err != nil {
					return err
				}
			}
		}
	}
	c.Flush()
	return c.Error()
}

func main() {
	limit := flag.Int("max-active", maxActive, "largest physical leaf count (2..9)")
	mixed := flag.Bool("mixed", false, "also check distinct mixed-width schedules")
	each := flag.Bool("all", false, "print a certificate for each source tree")
	flag.Parse()
	if err := run(os.Stdout, *limit, *mixed, *each); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
