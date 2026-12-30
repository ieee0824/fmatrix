// Command frontier checks complete integer products and prints work and
// operation counts. It does not measure elapsed time.
//
//	go run ./tools/mergecheck/frontier -max 64
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"fmatrix/factorgrid"
)

type experiment struct {
	n         int
	family    string
	a, b, ref []int64
	plan      *factorgrid.MergeTwoSide
	tree      *factorgrid.MergeTree
	perColumn uint64
	out       *csv.Writer
}

var header = []string{"family", "n", "method", "selected", "operations", "work",
	"leaf_cells", "transfers", "products", "meets", "cancelled", "right_inputs",
	"right_outputs", "nonzeros", "base_products", "base_adds", "differences",
	"restores", "shift_setup", "shift_adds", "shift_products", "center_adds",
	"recenters", "output_adds"}

func (e *experiment) record(method string, y []int64, selected, operations uint64, s *factorgrid.MergeFrontierStats) error {
	if !slices.Equal(e.ref, y) {
		return fmt.Errorf("%s n=%d method %s: dense product mismatch", e.family, e.n, method)
	}
	fields := make([]string, len(header))
	fields[0], fields[1], fields[2] = e.family, fmt.Sprint(e.n), method
	fields[3], fields[4] = fmt.Sprint(selected), fmt.Sprint(operations)
	if s != nil {
		values := []uint64{s.Work(), s.LeafCells, s.Transfers, s.Products, s.Meets,
			s.Cancelled, s.RightInputs, s.RightOutputs, s.Nonzeros, s.BaseProducts,
			s.BaseAdds, s.Differences, s.Restores, s.ShiftSetup, s.ShiftAdds,
			s.ShiftProducts, s.CenterAdds, s.Recenters, s.OutputAdds}
		for j, v := range values {
			fields[5+j] = fmt.Sprint(v)
		}
	}
	return e.out.Write(fields)
}

func (e *experiment) ordinary() error {
	y := make([]int64, len(e.ref))
	if err := e.tree.Mul(y, e.b, e.n, make([]int64, e.tree.WorkLen())); err != nil {
		return err
	}
	ops := e.perColumn * uint64(e.n)
	return e.record("left", y, ops, ops, nil)
}

func (e *experiment) table(method string, opt factorgrid.MergeTwoSideOptions) error {
	y := make([]int64, len(e.ref))
	s, err := e.plan.Evaluate(y, e.b, e.n, opt)
	if err != nil {
		return err
	}
	return e.record(method, y, s.SelectedOperations(), s.Operations(), nil)
}

func (e *experiment) frontier(method string, opt factorgrid.MergeFrontierOptions) error {
	y := make([]int64, len(e.ref))
	s, err := e.plan.Frontier(y, e.b, e.n, opt)
	if err != nil {
		return err
	}
	return e.record(method, y, s.Operations(), s.Operations(), &s)
}

// Give the old cut method the same first-column and optional left
// centering transforms. Even the shifted coefficient labels are free
// here: this control maps the known alphabet {1,3} to {-1,1}.
func (e *experiment) deltaCut(center bool) error {
	n, w := e.n, e.n-1
	first, y0 := make([]int64, n), make([]int64, n)
	delta := make([]int64, n*w)
	for k := range n {
		first[k] = e.b[k*n]
		for j := range w {
			delta[k*w+j] = e.b[k*n+j+1] - first[k]
		}
	}
	if err := e.tree.Mul(y0, first, 1, make([]int64, e.tree.WorkLen())); err != nil {
		return err
	}
	extra := e.perColumn + uint64(2*n*w)
	name, plan := "delta-cut", e.plan
	var shift []int64
	if center {
		name = "shift-cut"
		left := make([]int64, n*n)
		for i, x := range e.a {
			switch x {
			case 1:
				left[i] = -1
			case 3:
				left[i] = 1
			default:
				return fmt.Errorf("unexpected drift coefficient %d", x)
			}
		}
		var err error
		plan, err = factorgrid.CompileMergeTwoSide(left, n, n, factorgrid.MergeBalanced)
		if err != nil {
			return err
		}
		shift = slices.Clone(delta[:w])
		for k := 1; k < n; k++ {
			for j := range w {
				shift[j] += delta[k*w+j]
			}
		}
		for j := range shift {
			shift[j] *= 2
		}
		extra += uint64(2 * n * w)
	}
	z := make([]int64, n*w)
	s, err := plan.Evaluate(z, delta, w, factorgrid.MergeTwoSideOptions{})
	if err != nil {
		return err
	}
	y := make([]int64, n*n)
	for i := range n {
		y[i*n] = y0[i]
		for j := range w {
			v := z[i*w+j] + y0[i]
			if center {
				v += shift[j]
			}
			y[i*n+j+1] = v
		}
	}
	return e.record(name, y, s.SelectedOperations()+extra, s.Operations()+extra, nil)
}

func compare(out *csv.Writer, root int, family string) error {
	n := root * root
	a, b := matrices(root, family)
	tree, err := factorgrid.CompileMerge(a, n, n, factorgrid.MergeOptions{})
	if err != nil {
		return err
	}
	plan, err := factorgrid.CompileMergeTwoSide(a, n, n, factorgrid.MergeBalanced)
	if err != nil {
		return err
	}
	s := tree.Stats()
	e := experiment{n: n, a: a, b: b, ref: dense(a, b, n), family: family,
		plan: plan, tree: tree, perColumn: uint64(s.Additions + s.Multiplies), out: out}
	if err := e.ordinary(); err != nil {
		return err
	}
	if err := e.table("full", factorgrid.MergeTwoSideOptions{Full: true}); err != nil {
		return err
	}
	if err := e.table("cut", factorgrid.MergeTwoSideOptions{}); err != nil {
		return err
	}
	for mode, name := range []string{"values", "inputs", "physical"} {
		opt := factorgrid.MergeFrontierOptions{Columns: factorgrid.MergeFrontierColumns(mode)}
		if err := e.frontier(name, opt); err != nil {
			return err
		}
	}
	if family != "drift" {
		return nil
	}
	for _, shift := range []bool{false, true} {
		if err := e.deltaCut(shift); err != nil {
			return err
		}
	}
	opt := factorgrid.MergeFrontierOptions{Columns: factorgrid.FrontierPhysical, Center: true}
	if err := e.frontier("center", opt); err != nil {
		return err
	}
	opt.Difference = true
	if err := e.frontier("delta-center", opt); err != nil {
		return err
	}
	opt.Center, opt.Shift = false, 2
	if err := e.frontier("delta-shift", opt); err != nil {
		return err
	}
	opt.Columns = factorgrid.FrontierValues
	return e.frontier("delta-shift-values", opt)
}

func run(w io.Writer, limit int, controls bool) error {
	if limit != 16 && limit != 64 && limit != 256 {
		return fmt.Errorf("-max must be 16, 64 or 256")
	}
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	families := []string{"signed", "drift"}
	if controls {
		families = append(families, "repeated", "distinct")
	}
	for _, family := range families {
		for root := 4; root*root <= limit; root *= 2 {
			if family == "distinct" && root*root > 64 {
				continue
			}
			if err := compare(out, root, family); err != nil {
				return fmt.Errorf("%s n=%d: %w", family, root*root, err)
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	limit := flag.Int("max", 64, "largest matrix order (16, 64, 256)")
	controls := flag.Bool("controls", true, "include repeated pairs and distinct positive inputs")
	flag.Parse()
	if err := run(os.Stdout, *limit, *controls); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
