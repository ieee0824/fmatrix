// Rankperiod enumerates feasible small distance profiles and proves
// their entire maximum-gap functions. No hardware measurements.
package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"

	"fmatrix/internal/rankpack"
)

func number(x int) string { return strconv.Itoa(x) }

func join(v []uint32) string {
	a := make([]string, len(v))
	for i, x := range v {
		a[i] = strconv.FormatUint(uint64(x), 10)
	}
	return strings.Join(a, " ")
}

func classify(d []uint32) string {
	for _, test := range []struct {
		name string
		f    func([]uint32, uint32) (uint64, bool)
	}{{"density", rankpack.ConsecutiveGap}, {"residues", rankpack.ConsecutiveGapResidues}, {"spaced", rankpack.ConsecutiveGapPeriods}} {
		if _, ok := test.f(d, 4095); ok {
			return test.name
		}
	}
	return "machine"
}

func main() {
	kmax := flag.Int("kmax", 7, "largest group size (2..7)")
	top := flag.Int("limit", 15, "largest distance (1..15)")
	steps := flag.Int("steps", 4096, "maximum positions before vector equality")
	flag.Parse()
	if *kmax < 2 || *kmax > 7 || *top < 1 || *top > 15 {
		log.Fatal("invalid enumeration limits")
	}
	runtime.GOMAXPROCS(1)
	output := bufio.NewWriter(os.Stdout)
	w := csv.NewWriter(output)
	put := func(s ...string) {
		if err := w.Write(s); err != nil {
			log.Fatal(err)
		}
	}
	put("k", "limits", "class", "states", "checked_from", "checked_period", "start", "period", "gain", "rises", "max_gap_4096")
	var m rankpack.GapMachine
	profiles, positive := 0, 0
	for k := 2; k <= *kmax; k++ {
		d := make([]uint32, k-1)
		var enumerate func(int, uint32)
		enumerate = func(i int, lower uint32) {
			if i < len(d) {
				for x := max(lower, uint32(i+1)); x <= uint32(*top); x++ {
					d[i] = x
					enumerate(i+1, x)
				}
				return
			}
			profiles++
			first, exists := rankpack.FirstGap(d)
			if !exists {
				return
			}
			c, ok := m.Analyze(d, *steps)
			if !ok {
				log.Fatalf("no proof for %v within %d steps", d, *steps)
			}
			if c.At(first.Width) != 0 || c.At(first.Width+1) != 1 {
				log.Fatalf("wrong first gap for %v", d)
			}
			kind := classify(d)
			if law, ok := rankpack.ChainGap(d); ok {
				// The two proved continuations can be compared exactly on
				// one common period after the machine's initial segment.
				if c.Start != 0 || law.Period*uint64(c.Gain) != uint64(len(law.Rises)*c.Period) {
					log.Fatalf("inconsistent periods for %v", d)
				}
				for t := uint64(0); t <= law.Period*uint64(c.Period); t++ {
					if c.At(t) != law.At(t) {
						log.Fatalf("chain mismatch at %d %v", t, d)
					}
				}
				if kind == "machine" {
					kind = "chain"
				}
			}
			var rise []uint32
			for t := 1; t <= c.Start+c.Period; t++ {
				here := c.At(uint64(t))
				previous := c.At(uint64(t - 1))
				if here > previous && here == previous+1 {
					rise = append(rise, uint32(t))
				} else if here != previous {
					log.Fatalf("invalid increment %v", d)
				}
			}
			if kind != "machine" && kind != "chain" {
				// Both formulas are now periodic. Two periods also compare
				// slope: the analytic formulas have exactly one rise per cycle.
				after := c.Start + 2*c.Period + int(first.Width) + 1
				for t := 1; t <= after; t++ {
					x, yes := rankpack.ConsecutiveGapPeriods(d, uint32(t-1))
					if !yes || c.At(uint64(t)) != x {
						log.Fatalf("formula mismatch at %d %v", t, d)
					}
				}
				if c.Gain != 1 {
					log.Fatalf("period mismatch %v", d)
				}
			}
			put(number(k), join(d), kind, number(c.States), number(c.CheckedFrom), number(c.CheckedPeriod), number(c.Start), number(c.Period), number(c.Gain), join(rise), number(int(c.At(4096))))
			positive++
			if positive%1000 == 0 {
				fmt.Fprintln(os.Stderr, positive, "profiles proved")
			}
		}
		enumerate(0, 1)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
	if err := output.Flush(); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(os.Stderr, profiles, "profiles,", positive, "nonzero curves")
}
