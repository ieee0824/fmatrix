// Command summarize computes per-method medians and same-round ratios.
// Input files are kept separate even if the same shape occurs twice.
package main

import (
	"encoding/csv"
	"fmt"
	"io"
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
func value(v string) float64 {
	x, e := strconv.ParseFloat(v, 64)
	must(e)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		panic("non-finite sample")
	}
	return x
}
func med(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	slices.Sort(v)
	return .5 * (v[len(v)/2] + v[(len(v)-1)/2])
}
func main() {
	fmt.Println("file,kind,shape,method,rounds,median_us,min_us,max_us,base,paired_ratio,stable_pairs,stable_ratio,payload_bytes,left_bytes,valid_pmu,cycles,l1d_access,l1d_miss,l1d_miss_percent,cycles_per_us,cycle_pairs,paired_cycle_ratio,matched_clock_pairs,matched_clock_ratio,min_paired_ratio,max_paired_ratio")
	for _, name := range os.Args[1:] {
		process(os.Stdout, name)
	}
}
func process(out io.Writer, name string) {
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
	// The paired timing estimate assumes the next round reverses the
	// preceding order. Check this from the actual rows, independent of
	// the random seed. The original v1 pilot preceded this protocol.
	sequences := make(map[string]map[int][]string)
	warmup := make(map[string]string)
	version, cpu := "", ""
	for _, r := range lines[1:] {
		k := r[1] + "," + strings.Join(r[2:5], "x")
		round, err := strconv.Atoi(r[5])
		if err != nil || round < 0 && (mac || round != -1) || r[5] != strconv.Itoa(round) {
			panic("invalid round")
		}
		if value(r[8]) <= 0 {
			panic("invalid repetitions")
		}
		if !mac {
			if version == "" {
				version = r[14]
			}
			if r[14] != version || version == "" {
				panic("different app versions")
			}
			key := k + "," + r[7]
			meta := strings.Join([]string{r[8], r[11], r[12], r[13], r[15]}, ",")
			if round == -1 {
				if warmup[key] != "" {
					panic("duplicate warmup")
				}
				warmup[key] = meta
				continue
			}
			if warmup[key] != meta {
				panic("changed input, verification or missing warmup: " + key)
			}
			if len(r) == 22 {
				id := r[20] + "," + r[21]
				if cpu == "" {
					cpu = id
				}
				if r[20] == "" || r[21] == "" || cpu != id {
					panic("different or missing CPU identifiers")
				}
			}
		}
		if sequences[k] == nil {
			sequences[k] = make(map[int][]string)
		}
		seq := sequences[k][round]
		if r[6] != strconv.Itoa(len(seq)) {
			panic("incorrect position within round")
		}
		if round%2 == 1 && version != "1" {
			prev := sequences[k][round-1]
			if len(seq) >= len(prev) || prev[len(prev)-len(seq)-1] != r[7] {
				panic("order not reversed")
			}
		}
		sequences[k][round] = append(seq, r[7])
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
			if value(r[15]) < 0 || value(r[15]) > 2e-5 {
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
	if len(order) == 0 {
		panic("no timed rounds")
	}
	timed := 0
	for _, g := range data {
		timed += len(g)
		for _, rr := range g {
			for i := range len(rr) {
				if _, ok := rr[strconv.Itoa(i)]; !ok {
					panic("gap in rounds")
				}
			}
		}
	}
	if !mac && timed != len(warmup) {
		panic("incomplete warmup set")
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
			for _, b := range []string{"vfp", "stripe", "packed", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32", "panel4", "panel", "ijk", "ikj"} {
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
			var cycleRatios, matched []float64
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
						if b.pmu {
							cycleRatios = append(cycleRatios, b.cycles/z.cycles)
							if max(z.mhz, b.mhz) <= 1.02*min(z.mhz, b.mhz) {
								matched = append(matched, b.us/z.us)
							}
						}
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
			optional := func(v []float64) string {
				if len(v) == 0 {
					return ""
				}
				return fmt.Sprintf("%.4f", med(v))
			}
			_, err := fmt.Fprintf(out, "%s,%s,%s,%d,%.4f,%.4f,%.4f,%s,%.4f,%d,%s,%d,%d,%s,%d,%s,%d,%s,%.4f,%.4f\n", name, k, m, len(raw), med(raw), slices.Min(raw), slices.Max(raw), base, med(all), len(stable), filtered, total, left, extra, len(cycleRatios), optional(cycleRatios), len(matched), optional(matched), slices.Min(all), slices.Max(all))
			must(err)
		}
	}
}
