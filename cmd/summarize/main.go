// Command summarize computes per-method medians and same-round ratios.
// Input files are kept separate even if the same shape occurs twice.
package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type measurement struct {
	us, pre, post, cpu              float64
	total, left                     int
	cycles, access, miss, rate, mhz float64
	pmu                             bool
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func value(v string) float64 { x, e := strconv.ParseFloat(v, 64); must(e); return x }
func med(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	slices.Sort(v)
	return .5 * (v[len(v)/2] + v[(len(v)-1)/2])
}
func main() {
	fmt.Println("file,kind,shape,method,rounds,median_us,min_us,max_us,base,paired_ratio,stable_pairs,stable_ratio,payload_bytes,left_bytes,valid_pmu,cycles,l1d_access,l1d_miss,l1d_miss_percent,cycles_per_us")
	for _, name := range os.Args[1:] {
		process(name)
	}
}
func process(name string) {
	f, e := os.Open(name)
	must(e)
	lines, e := csv.NewReader(f).ReadAll()
	must(e)
	must(f.Close())
	if len(lines) < 2 {
		panic("no measurements in " + name)
	}
	mac := lines[0][0] == "time"
	if (mac && len(lines[0]) != 13) || (!mac && ((len(lines[0]) != 16 && len(lines[0]) != 22) || lines[0][8] != "reps")) {
		panic("expected Mac or Pi bench CSV")
	}
	type byRound map[string]measurement
	type byMethod map[string]byRound
	data := make(map[string]byMethod)
	var order []string
	for _, r := range lines[1:] {
		if r[5] == "-1" {
			continue
		}
		k := r[1] + "," + strings.Join(r[2:5], "x")
		if data[k] == nil {
			data[k] = byMethod{}
			order = append(order, k)
		}
		if data[k][r[7]] == nil {
			data[k][r[7]] = byRound{}
		}
		if _, ok := data[k][r[7]][r[5]]; ok {
			panic("duplicate")
		}
		var a measurement
		if mac {
			a.us = value(r[9]) / 1000
			a.cpu = value(r[10])
			a.pre = value(r[11])
			a.post = value(r[12])
		} else {
			a.us = value(r[9]) / value(r[8])
			a.total = int(value(r[11])) - 24
			a.left = int(value(r[12]))
			if !(value(r[15]) <= 2e-5) {
				panic("unverified product")
			}
			if len(r) == 22 && value(r[19]) == 0 {
				reps, cycles, access, miss := value(r[8]), value(r[16]), value(r[17]), value(r[18])
				if cycles > 0 && access > 0 && miss >= 0 && miss <= access && a.us > 0 {
					a.pmu = true
					a.cycles = cycles / reps
					a.access = access / reps
					a.miss = miss / reps
					a.rate = 100 * miss / access
					a.mhz = a.cycles / a.us
				}
			}
		}
		if !(a.us > 0) {
			panic("invalid time")
		}
		data[k][r[7]][r[5]] = a
	}
	for _, k := range order {
		g := data[k]
		base := "vfp"
		if mac {
			base = "accelerate"
		} else {
			// Pick once per shape, not once per pair: compare with the fastest
			// median among the available uncompressed kernels on the same board.
			best := math.Inf(1)
			for _, b := range []string{"vfp", "stripe", "packed", "panel", "ijk", "ikj"} {
				var times []float64
				for _, z := range g[b] {
					times = append(times, z.us)
				}
				if len(times) > 0 && med(times) < best {
					base, best = b, med(times)
				}
			}
		}
		var methods []string
		for m := range g {
			methods = append(methods, m)
		}
		slices.Sort(methods)
		for _, m := range methods {
			var raw, all, stable, cycles, access, miss, rates, mhz []float64
			var total, left int
			for round, z := range g[m] {
				b, ok := g[base][round]
				if !ok {
					panic("missing control")
				}
				raw = append(raw, z.us)
				all = append(all, b.us/z.us)
				if mac {
					hi := max(z.pre, z.post, b.pre, b.post)
					lo := min(z.pre, z.post, b.pre, b.post)
					if hi <= lo*1.1 && min(z.cpu, b.cpu) >= .9 && max(z.cpu, b.cpu) <= 1.1 {
						stable = append(stable, b.us/z.us)
					}
				} else {
					if total != 0 && (z.total != total || z.left != left) {
						panic("changed input size")
					}
					total = z.total
					left = z.left
					if z.pmu {
						cycles = append(cycles, z.cycles)
						access = append(access, z.access)
						miss = append(miss, z.miss)
						rates = append(rates, z.rate)
						mhz = append(mhz, z.mhz)
					}
				}
			}
			if len(all) != len(g[base]) {
				panic("incomplete pairs")
			}
			filtered := ""
			if len(stable) > 0 {
				filtered = fmt.Sprintf("%.4f", med(stable))
			}
			extra := "0,,,,,"
			if len(cycles) > 0 {
				extra = fmt.Sprintf("%d,%.2f,%.2f,%.2f,%.5f,%.3f", len(cycles), med(cycles), med(access), med(miss), med(rates), med(mhz))
			}
			fmt.Printf("%s,%s,%s,%d,%.4f,%.4f,%.4f,%s,%.4f,%d,%s,%d,%d,%s\n", name, k, m, len(raw), med(raw), slices.Min(raw), slices.Max(raw), base, med(all), len(stable), filtered, total, left, extra)
		}
	}
}
