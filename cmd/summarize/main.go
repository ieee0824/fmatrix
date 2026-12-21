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
	us, pre, post, cpu float64
	total, left        int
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
	fmt.Println("file,kind,shape,method,rounds,median_us,min_us,max_us,base,paired_ratio,stable_pairs,stable_ratio,payload_bytes,left_bytes")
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
	if !mac && lines[0][8] != "reps" {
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
		}
		data[k][r[7]][r[5]] = a
	}
	for _, k := range order {
		g := data[k]
		base := "vfp"
		if mac {
			base = "accelerate"
		} else if g[base] == nil {
			base = "panel"
		}
		var methods []string
		for m := range g {
			methods = append(methods, m)
		}
		slices.Sort(methods)
		for _, m := range methods {
			var raw, all, stable []float64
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
					total = z.total
					left = z.left
				}
			}
			if len(all) != len(g[base]) {
				panic("incomplete pairs")
			}
			filtered := ""
			if len(stable) > 0 {
				filtered = fmt.Sprintf("%.4f", med(stable))
			}
			fmt.Printf("%s,%s,%s,%d,%.4f,%.4f,%.4f,%s,%.4f,%d,%s,%d,%d\n", name, k, m, len(raw), med(raw), slices.Min(raw), slices.Max(raw), base, med(all), len(stable), filtered, total, left)
		}
	}
}
