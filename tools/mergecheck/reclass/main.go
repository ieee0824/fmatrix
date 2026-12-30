// Command reclass checks exact integer matrix products and arithmetic
// counts in both orientations. It reports no timings and uses no network.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const header = "case,direction,seed,m,d,w,rank_a_65521,rank_b_65521,c_loss_nodes,q_loss_nodes," +
	"keep_c,keep_q,raw_full,value_full,raw_selected,value_selected,raw_paid,value_paid," +
	"value_discarded,value_cuts,value_cells,left_only,right_only,offset,default_prep,default_run,lookup8_prep,lookup8_run"

func record(w *csv.Writer, x problem, probe bool) error {
	want, err := dense(x.a, x.b)
	if err != nil {
		return err
	}
	at, bt, wt := x.a.transpose(), x.b.transpose(), want.transpose()
	left, err := oneSide(x.a, x.b, want)
	if err != nil {
		return err
	}
	right, err := oneSide(bt, at, wt)
	if err != nil {
		return err
	}
	ra, rb := rank65521(x.a), rank65521(x.b)
	for _, direction := range []string{"AB", "BtAt"} {
		a, b, output := x.a, x.b, want
		if direction == "BtAt" {
			a, b, output = bt, at, wt
			ra, rb = rb, ra
			left, right = right, left
		}
		z, e := compare(a, b, output, probe || a.c <= 8)
		if e != nil {
			return fmt.Errorf("%s: %w", direction, e)
		}
		fields := []any{x.name, direction, x.seed, a.r, a.c, b.c, ra, rb,
			z.merged, z.saved, z.keepC, z.keepQ, z.raw, z.image, z.rawBest, z.best, z.rawPaid, z.paid,
			z.extra, z.cuts, z.cells, left, right, z.base, z.defaultPrep, z.defaultRun, z.lookupPrep, z.lookupRun}
		row := make([]string, len(fields))
		for i, field := range fields {
			row[i] = fmt.Sprint(field)
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}

func run(out io.Writer, dir string, sweep, probe bool) error {
	cases := examples(sweep)
	if graphID(cases[0].a) != 0x328076050428a165 {
		return fmt.Errorf("queen8_8 does not match the SGB adjacency")
	}
	if dir != "" {
		g, err := miles(dir)
		if err != nil {
			return err
		}
		cases = append(cases, g...)
	}
	w := csv.NewWriter(out)
	if err := w.Write(strings.Split(header, ",")); err != nil {
		return err
	}
	for _, x := range cases {
		if err := record(w, x, probe); err != nil {
			return fmt.Errorf("%s seed %d: %w", x.name, x.seed, err)
		}
	}
	w.Flush()
	return w.Error()
}

func main() {
	dir := flag.String("miles", "", "optional directory containing miles250.col and miles500.col")
	sweep := flag.Bool("sweep", false, "all widths 128,256,512 and seeds 73..81 for both sampling schemes")
	probe := flag.Bool("probes", false, "check all output deletion thresholds on the larger cases too")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(os.Stdout, *dir, *sweep, *probe); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
