// Command benchcheck measures only the independent reference product.
// It has no access to a candidate, its schedule or any past result.
// The CSV includes all samples, even if a batch is unstable.
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"

	"fmatrix/internal/single"
)

const batches = 6

// Require stability locally AND across batches. A long, steady
// slowdown need not fail this screen. Keep the absolute times.
func check(ns [batches][32]float64) (int, float64, float64, bool) {
	passed := 0
	var all [32 * batches]float64
	for i, row := range ns {
		slices.Sort(row[:])
		if row[3] > 0 && row[28] <= row[3]*1.10 {
			passed++
		}
		copy(all[i*32:], row[:])
	}
	slices.Sort(all[:])
	cut := len(all) / 10
	lo, hi := all[cut], all[len(all)-1-cut]
	return passed, lo, hi, passed >= 5 && lo > 0 && hi <= 1.10*lo
}

func main() {
	defer single.Start()()
	var samples [batches][32]float64
	var reps [batches]int
	var raw [batches][32]time.Duration
	for i := range batches {
		reps[i], raw[i] = single.ReferenceWindow(20 * time.Millisecond)
		for j, t := range raw[i] {
			samples[i][j] = float64(t) / float64(reps[i])
		}
	}
	w := csv.NewWriter(os.Stdout)
	if err := w.Write([]string{"batch", "index", "reps", "wall_ns"}); err != nil {
		panic(err)
	}
	for i, v := range raw {
		for j, t := range v {
			if err := w.Write([]string{strconv.Itoa(i), strconv.Itoa(j), strconv.Itoa(reps[i]), strconv.FormatInt(int64(t), 10)}); err != nil {
				panic(err)
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		panic(err)
	}
	passed, lo, hi, ok := check(samples)
	fmt.Fprintf(os.Stderr, "passed=%d/%d lower_ns=%.2f upper_ns=%.2f dispersion=%.5f stable=%v\n", passed, batches, lo, hi, hi/lo, ok)
}
