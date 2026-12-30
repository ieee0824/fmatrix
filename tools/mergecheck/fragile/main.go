// Command fragile counts work on two dense families and their
// sign-flipped partners. The optional -time mode has a fixed roster.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"fmatrix/factorgrid"
	"fmatrix/internal/benchpair"
)

const header = "r,n,k,family,seed,case,flipped_rows,direction,method,verified_cells,sum,abs_sum," +
	"products,adds,negations,operations,repairs,plan_leaves,plan_pairs,edges,pairs,cancelled,probes," +
	"primitive_dots,nonzero_dots,residual_dots,offset_width,offset_dots,output_updates,gcd_remainders,divisions"

type sample struct {
	direction, method string
	layout            factorgrid.MergeFlowLayout
	work              factorgrid.MergeFlowStats
	table             tableCounts
}

// All generated products and partial sums fit in int64, even before
// any cancellation. Compute the dense product without exploiting signs.
func dense(a, b []int64, n int) []int64 {
	out := make([]int64, n*n)
	for i := range n {
		row := out[i*n : (i+1)*n]
		for k, x := range a[i*n : (i+1)*n] {
			right := b[k*n : (k+1)*n]
			if k == 0 {
				for j, v := range right {
					row[j] = x * v
				}
			} else {
				for j, v := range right {
					row[j] += x * v
				}
			}
		}
	}
	return out
}

func transpose(a []int64, n int) []int64 {
	out := make([]int64, len(a))
	for i := range n {
		for j := range n {
			out[j*n+i] = a[i*n+j]
		}
	}
	return out
}

func compare(method string, got, want []int64, n int) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s output length %d instead of %d", method, len(got), len(want))
	}
	for i, x := range got {
		if x != want[i] {
			return fmt.Errorf("%s at (%d,%d): got %d want %d", method, i/n, i%n, x, want[i])
		}
	}
	return nil
}

var policies = []struct {
	name string
	mode factorgrid.MergeFlowMode
}{
	{"static", factorgrid.FlowDense},
	{"deferred", factorgrid.FlowDeferred},
	{"guarded", factorgrid.FlowGuarded},
	{"credit", factorgrid.FlowCredit},
	{"immediate", factorgrid.FlowImmediate},
	{"positive", factorgrid.FlowPositive},
	{"ready", factorgrid.FlowReady},
}

func flows(p *factorgrid.MergeFlow, dir string, rhs, want []int64) ([]sample, error) {
	n := p.Rows()
	out := make([]int64, n*n)
	worker := p.NewWorker()
	layout := p.Layout()
	var reference factorgrid.MergeFlowStats
	rows := make([]sample, 0, len(policies))
	for _, policy := range policies {
		stats, err := worker.Mul(out, rhs, n, policy.mode)
		if err != nil {
			return nil, err
		}
		if err := compare(dir+"/"+policy.name, out, want, n); err != nil {
			return nil, err
		}
		if stats.Inputs != uint64(len(rhs)) || stats.Outputs != uint64(len(out)) ||
			stats.Edges != stats.Pairs+stats.Adds || stats.Cancelled > stats.Adds {
			return nil, fmt.Errorf("%s/%s inconsistent counts", dir, policy.name)
		}
		switch policy.mode {
		case factorgrid.FlowDense:
			if stats.Adds != uint64(n)*uint64(layout.Pairs) {
				return nil, fmt.Errorf("%s static plan count mismatch", dir)
			}
		case factorgrid.FlowDeferred:
			reference = stats
		default:
			if stats.Edges != reference.Edges || stats.Adds != reference.Adds ||
				stats.Cancelled != reference.Cancelled || stats.Products != reference.Products {
				return nil, fmt.Errorf("%s/%s altered active support", dir, policy.name)
			}
		}
		rows = append(rows, sample{direction: dir, method: policy.name, layout: layout, work: stats})
	}
	return rows, nil
}

func measure(x *instance, left *factorgrid.MergeFlow, at []int64, flipped bool) ([]sample, int64, int64, error) {
	n, b := x.n, x.b
	if flipped {
		b = x.flip()
	}
	want := dense(x.a, b, n)
	if err := x.verify(want, flipped); err != nil {
		return nil, 0, 0, err
	}
	var sum, absSum int64
	for _, v := range want {
		sum += v
		if v < 0 {
			v = -v
		}
		absSum += v
	}
	cells := uint64(n) * uint64(n)
	rows := []sample{{direction: "AB", method: "dense", work: factorgrid.MergeFlowStats{
		Products: cells * uint64(n), Adds: cells * uint64(n-1),
	}}}
	for _, center := range []bool{false, true} {
		method := "primitive"
		if center {
			method = "majority"
		}
		out, count, err := tableProduct(x.a, b, n, x.r, center)
		if err != nil {
			return nil, 0, 0, err
		}
		if err := compare(method, out, want, n); err != nil {
			return nil, 0, 0, err
		}
		work := factorgrid.MergeFlowStats{Products: count.products, Adds: count.adds}
		rows = append(rows, sample{direction: "AB", method: method, work: work, table: count})
	}
	aRows, err := flows(left, "AB", b, want)
	if err != nil {
		return nil, 0, 0, err
	}
	right, err := factorgrid.CompileMergeFlow(transpose(b, n), n, n, factorgrid.MergeBalanced)
	if err != nil {
		return nil, 0, 0, err
	}
	bRows, err := flows(right, "BtAt", at, transpose(want, n))
	if err != nil {
		return nil, 0, 0, err
	}
	return append(append(rows, aRows...), bRows...), sum, absSum, nil
}

func record(w *csv.Writer, r int, pooled bool, seed uint32) error {
	x, err := generate(r, pooled, seed)
	if err != nil {
		return err
	}
	left, err := factorgrid.CompileMergeFlow(x.a, x.n, x.n, factorgrid.MergeBalanced)
	if err != nil {
		return err
	}
	at := transpose(x.a, x.n)
	family := "individual"
	if pooled {
		family = "pooled"
	}
	var original []sample
	for _, flip := range []bool{false, true} {
		label, changed := "original", 0
		if flip {
			label, changed = "flipped", 2*r/x.k
		}
		rows, sum, absSum, err := measure(&x, left, at, flip)
		if err != nil {
			return fmt.Errorf("r=%d %s %s: %w", r, family, label, err)
		}
		for i, row := range rows {
			p, s, c := row.layout, row.work, row.table
			if flip && (p.Pairs != original[i].layout.Pairs || p.Leaves != original[i].layout.Leaves) {
				return fmt.Errorf("sign flip changed the static circuit size")
			}
			values := []any{r, x.n, x.k, family, seed, label, changed, row.direction, row.method,
				x.n * x.n, sum, absSum, s.Products, s.Adds, s.Negations, s.Operations(), s.Repairs,
				p.Leaves, p.Pairs, s.Edges, s.Pairs, s.Cancelled, s.Probes, c.dots, c.nonzeros,
				c.residual, c.offsets, c.offsetDots, c.writes, c.remainders, c.divisions}
			data := make([]string, len(values))
			for j, v := range values {
				data[j] = fmt.Sprint(v)
			}
			if err := w.Write(data); err != nil {
				return err
			}
		}
		original = rows
	}
	return nil
}

func run(out io.Writer, sizes, family string, seed uint64) error {
	if seed == 0 || seed > 1<<32-1 {
		return fmt.Errorf("seed must be in 1..4294967295")
	}
	if family != "both" && family != "individual" && family != "pooled" {
		return fmt.Errorf("invalid family %q", family)
	}
	var inputs []int
	for _, item := range strings.Split(sizes, ",") {
		r, err := strconv.Atoi(item)
		if err != nil || r != 8 && r != 16 && r != 32 {
			return fmt.Errorf("unsupported r=%q, choose 8,16,32", item)
		}
		inputs = append(inputs, r)
	}
	w := csv.NewWriter(out)
	if err := w.Write(strings.Split(header, ",")); err != nil {
		return err
	}
	for _, r := range inputs {
		for _, pooled := range []bool{false, true} {
			if pooled && family == "individual" || !pooled && family == "pooled" {
				continue
			}
			if err := record(w, r, pooled, uint32(seed)); err != nil {
				return err
			}
		}
	}
	w.Flush()
	return w.Error()
}

func main() {
	sizes := flag.String("r", "8,16", "comma-separated block lengths 8,16,32; square matrix order is r*r")
	family := flag.String("family", "both", "individual, pooled or both")
	seed := flag.Uint64("seed", 4723, "nonzero 32-bit seed")
	timed := flag.Bool("time", false, "run matched products on the seven pooled cases")
	cmd := benchpair.Register(flag.CommandLine, 55201)
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		counts := f.Name == "r" || f.Name == "family" || f.Name == "seed"
		if f.Name != "time" && counts == *timed {
			panic("option for the wrong mode: -" + f.Name)
		}
	})
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *timed {
		cmd.Execute(timedJobs(), "positive")
		return
	}
	if err := run(os.Stdout, *sizes, *family, *seed); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
