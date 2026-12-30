// Command transfers checks reversible storage schedules on fixed
// definition/use traces. It counts value transfers, not elapsed time.
//
//	go run ./tools/mergecheck/transfers
//	go run ./tools/mergecheck/transfers -events AXXYYBAUUVVB -fast 1 -detail
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
)

type example struct {
	name, events string
	fast         int
}

var examples = []example{
	{"delayed", "AXXYYBAUUVVB", 1},
	{"same-misses", "ABABBAABBA", 1},
	{"tradeoff", "ACBDDDCACABCDBDBCCDBCAD", 2},
	{"copies", "ABBAACCAADDA", 1},
}

func decimal(n int) string { return strconv.Itoa(n) }

func position(b bank, r record) string {
	switch b {
	case fastBank:
		return "F" + decimal(r.fast)
	case slowBank:
		return "S" + decimal(r.slow)
	default:
		return "-"
	}
}

func compare(dst io.Writer, cases []example, cost prices, detail bool) error {
	if err := cost.validate(); err != nil {
		return err
	}
	out := csv.NewWriter(dst)
	header := []string{
		"case", "method", "events", "values", "peak", "fast", "slow",
		"misses", "slow_runs", "delayed", "fast_ids", "slow_ids", "stream_bytes",
		"forward_reads", "forward_writes", "transpose_reads", "transpose_writes",
		"forward_weight", "transpose_weight", "weighted_transfers",
	}
	if detail {
		header = []string{"case", "method", "event", "value", "gap", "before", "after", "delayed_spill"}
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, e := range cases {
		t, err := parseTrace(e.events)
		if err != nil {
			return err
		}
		if e.fast < 0 || e.fast > maxEvents {
			return fmt.Errorf("fast slots must be in 0..%d", maxEvents)
		}
		for _, name := range []string{"greedy", "flow"} {
			var hot []bool
			if name == "greedy" {
				hot = t.greedy(e.fast)
			} else {
				hot = t.optimal(e.fast, cost)
			}
			p := t.pack(hot, e.fast)
			z := t.verify(hot, p)
			if detail {
				p.walk(false, func(i int, r record) {
					gap, spill := "-", "-"
					if hot[i] {
						gap = "F"
					} else if t.next[i] >= 0 {
						gap = "S"
					}
					if r.move {
						spill = position(fastBank, r) + "->" + position(slowBank, r)
					}
					if err == nil {
						err = out.Write([]string{e.name, name, decimal(i), string(t.events[i]),
							gap, position(r.before, r), position(r.after, r), spill})
					}
				})
			} else {
				err = out.Write([]string{
					e.name, name, decimal(len(t.events)), decimal(t.values), decimal(t.peak),
					decimal(p.fastSlots), decimal(p.slowSlots), decimal(z.misses), decimal(z.runs),
					decimal(z.delayed), decimal(p.fast.n), decimal(p.slow.n), decimal(p.bytes()),
					decimal(z.forward.reads), decimal(z.forward.writes),
					decimal(z.transpose.reads), decimal(z.transpose.writes),
					strconv.FormatInt(cost.forward, 10), strconv.FormatInt(cost.transpose, 10),
					strconv.FormatInt(cost.charge(z.misses, z.runs), 10),
				})
			}
			if err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	events := flag.String("events", "", "event sequence, one rune per value; omit for built-in cases")
	fast := flag.Int("fast", 1, "fast slots for a custom event sequence")
	fw := flag.Int64("forward", 1, "weight of a forward transfer")
	tr := flag.Int64("transpose", 1, "weight of a transpose transfer")
	detail := flag.Bool("detail", false, "show locations and delayed spills in event order")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	cases := examples
	if *events != "" {
		cases = []example{{"custom", *events, *fast}}
	}
	if err := compare(os.Stdout, cases, prices{*fw, *tr}, *detail); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
