// Command traincases checks operation prices. It performs no timing and
// writes no matrix entries or vectors.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
)

var columns = []string{"case", "m", "d", "n", "fee", "plan", "mode", "pairs", "lower", "train", "upper", "opt", "new", "new_opt", "passes", "single", "checks"}

func writeCSV(dst io.Writer, cases []example, only string, fee uint32) error {
	w := csv.NewWriter(dst)
	if err := w.Write(columns); err != nil {
		return err
	}
	found := false
	u := func(v uint64) string { return strconv.FormatUint(v, 10) }
	for _, c := range cases {
		if only != "" && only != c.name {
			continue
		}
		found = true
		b, err := audit(c, fee)
		if err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		for _, r := range b.rows {
			var lower, upper, passes, single, checks string
			if s := r.stats; s != nil {
				lower, upper = u(s.Lower), u(s.Upper)
				passes, checks = strconv.Itoa(s.Rechecks), u(s.Checks)
				if s.Rechecks > 0 {
					single = u(s.BestSingle)
				}
			}
			if err := w.Write([]string{c.name, strconv.Itoa(c.m), strconv.Itoa(c.d), strconv.Itoa(c.n),
				u(uint64(fee)), r.method, r.chosen, strconv.Itoa(r.pairs), lower, u(r.train), upper,
				u(b.opt), u(r.future), u(b.newOpt), passes, single, checks}); err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("case %q not found in this set", only)
	}
	w.Flush()
	return w.Error()
}

func command() error {
	set := flag.String("set", "synthetic", "synthetic, public or weights")
	dir := flag.String("dir", "", "directory of .pmm1 files for -set public")
	filter := flag.String("case", "", "report one exact case name")
	fee := flag.Uint64("fee", 0, "nonnegative static charge per binary gate, once per sample batch")
	flag.Parse()
	if flag.NArg() != 0 || *fee > 1<<32-1 {
		return fmt.Errorf("expected flags and uint32 fee")
	}
	var cases []example
	var err error
	if *set == "synthetic" {
		cases, err = synthetic()
	} else {
		cases, err = external(*set, *dir)
	}
	if err != nil {
		return err
	}
	return writeCSV(os.Stdout, cases, *filter, uint32(*fee))
}

func main() {
	if err := command(); err != nil {
		fmt.Fprintln(os.Stderr, "traincases:", err)
		os.Exit(1)
	}
}
