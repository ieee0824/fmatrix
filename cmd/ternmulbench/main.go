//go:build darwin || linux

// Command ternmulbench verifies and compares exact signed matrix products
// on a single OS thread. It never reads an input model or a device.
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"fmatrix/internal/single"
)

func methods(s shape, blas bool) []string {
	if patchBand(s.band) {
		return patchMethods(s)
	}
	if routingBand(s.band) {
		return routingMethods(s)
	}
	if rescueBand(s.band) {
		return rescueMethods(s)
	}
	if linearBand(s.band) {
		return linearMethods(s)
	}
	switch s.band {
	case "together", "together4":
		choices := []string{"auto", "alias", "nine18"}
		if s.n != 4 {
			choices = append(choices, "nine36")
		}
		choices = append(choices, "cover", "route", "fringe", "apart", "pairs", "together", "copytogether")
		if s.n != 4 {
			choices = append(choices, "row8")
		}
		ctrl := "tile8"
		if s.n == 1 {
			ctrl = "vec8"
			if s.k == 128 {
				ctrl = "pinned"
			}
		}
		return append(choices, "dense", ctrl)
	case "fringe":
		ctrl := "vec8"
		if s.n == 2 {
			ctrl = "tile8"
		} else if s.k == 128 {
			ctrl = "pinned"
		}
		return []string{"auto", "alias", "nine18", "nine36", "cover", "route", "fringe", "fringe128", "copyfringe", "row8", "dense", ctrl}
	case "fringe4":
		return []string{"auto", "alias", "nine18", "cover", "route", "fringe", "fringe128", "copyfringe", "dense", "tile8"}
	case "edgerule":
		ctrl := "vec8"
		if s.n == 2 {
			ctrl = "tile8"
		}
		return []string{"auto", "alias", "nine18", "nine36", "cover", "copycover", "route", "row8", "dense", ctrl}
	case "edgerule4":
		return []string{"auto", "alias", "nine18", "cover", "copycover", "route", "dense", "tile8"}
	case "cover":
		v := []string{"auto", "alias", "nine18", "nine36", "cover", "copycover", "s10", "s30", "o30", "b16", "b48", "row8", "dense"}
		if s.n == 2 {
			return append(v, "tile8")
		}
		if s.k == 128 {
			return append(v, "pinned", "balanced")
		}
		return append(v, "vec8")
	case "cover4":
		return []string{"auto", "alias", "nine18", "cover", "copycover", "pair", "base4", "six", "over6", "dense", "tile8"}
	case "nine":
		v := []string{"auto", "alias", "nine18", "nine36", "same9", "b16", "b48", "s10", "s30", "look30", "sh30", "carry", "row8", "dense"}
		if s.k == 128 {
			v = append(v, "balanced")
		}
		if s.n == 2 {
			return append(v, "tile8")
		}
		if s.k == 128 {
			return append(v, "pinned")
		}
		return append(v, "vec8")
	case "nine4":
		return []string{"auto", "alias", "nine18", "same9", "base4", "pair", "look", "shift", "halves", "six", "short", "dense", "tile8"}
	case "radix":
		v := []string{"auto", "alias", "look30", "sh30", "look10", "sh10", "look40", "sh40", "same30",
			"b16", "b48", "s10", "s30", "f10", "f40", "carry", "row8", "dense"}
		if s.k == 128 {
			v = append(v, "balanced")
		}
		if s.n == 2 {
			return append(v, "tile8")
		}
		if s.k == 128 {
			return append(v, "pinned")
		}
		return append(v, "vec8")
	case "radwide":
		return []string{"auto", "alias", "look", "shift", "samelook", "halves", "six", "short", "base4", "dense", "tile8"}
	case "sum2":
		list := []string{"auto", "alias", "direct", "added", "again", "row8", "dense", "tile8"}
		if s.k%128 == 0 {
			return append(list, "b16", "b48", "f10", "f40", "s10", "s30")
		}
		return list
	case "strips", "stripedge":
		list := []string{"auto", "alias", "b16", "b48", "same48", "f10", "f40", "s10", "s30", "carry", "dense"}
		if s.band == "stripedge" {
			list = append(list, "o40", "o30")
		}
		if s.k == 128 {
			list = append(list, "balanced")
		}
		if s.n == 2 {
			return append(list, "tile8")
		}
		if s.k == 128 {
			return append(list, "pinned")
		}
		return append(list, "vec8")
	case "wing":
		methods := []string{"auto", "alias", "halves", "short", "twin", "six", "base4", "dense", "tile8"}
		if s.n == 4 {
			methods = append(methods, "carry")
		}
		return methods
	case "wingtail":
		return []string{"auto", "alias", "six", "over6", "halves", "over5", "short", "over84", "base4", "dense", "tile8"}
	case "carry", "carrylong":
		base := []string{"auto", "alias", "carry", "dense"}
		if s.n == 4 {
			return append(base, "span", "tile8")
		}
		if s.k == 128 {
			if s.n == 1 {
				return append(base, "balanced", "pinned")
			}
			return append(base, "balanced", "tile8")
		}
		if s.n == 1 {
			return append(base, "vec8")
		}
		return append(base, "tile8")
	case "duets":
		if s.n == 1 {
			return []string{"auto", "alias", "body", "rows", "duo", "balanced", "dense", "pinned"}
		}
		return []string{"auto", "alias", "body", "duo", "balanced", "dense", "tile8"}
	case "spans":
		base := []string{"auto", "alias", "span", "pair", "dense", "tile8"}
		if s.k == 128 {
			return append(base, "wide")
		}
		return base
	case "edge3":
		return []string{"auto", "alias", "direct", "four", "dense"}
	case "lanes":
		switch s.n {
		case 1:
			return []string{"auto", "body", "lane", "dup", "rows", "dense", "pinned"}
		case 2, 3:
			return []string{"auto", "body", "dense", "tile8", "four"}
		case 4:
			return []string{"auto", "body", "dense", "tile8", "wide"}
		}
	case "tails":
		return []string{"auto", "direct", "dense"}
	case "streaming":
		if s.n == 1 {
			return []string{"auto", "dense", "vec8"}
		}
		return []string{"auto", "dense", "tile8", "tile4"}
	}
	v := []string{"auto", "dense", "vec2"}
	if s.n == 1 {
		v = append(v, "vec4", "vec8")
	} else {
		v = append(v, "tile4", "tile8")
	}
	if s.k == 128 && s.n == 1 {
		v = append(v, "pinned")
	}
	if s.n < 4 {
		v = append(v, "four")
	}
	if s.k%128 != 0 {
		v = append(v, "direct")
	}
	if blas {
		v = append(v, "blas")
	}
	return v
}

func main() {
	set := flag.String("set", "pilot", "check, pilot, lanes, tails, streaming, duets, spans, edge3, carry, carrylong, wing, wingtail, strips, stripedge, sum2, radix, radwide, nine, nine4, cover, cover4, edgerule, edgerule4, fringe, fringe4, together, together4, linear, rescue, routing, classify, patch, burst, positions, fold or confirm")
	phase := flag.String("phase", "verify", "verify, mul, pack or profile (linear, rescue, routing or patch)")
	series := flag.Uint64("series", 1, "order series number")
	pairs := flag.Int("pairs", 4, "shuffled then reversed pairs per case")
	target := flag.Duration("target", 5*time.Millisecond, "approximate time per sample")
	probe := flag.Duration("probe", time.Millisecond, "approximate time per external probe")
	only := flag.String("case", ".", "keep case IDs matching the regular expression")
	which := flag.String("methods", "", "override comma-separated methods")
	blas := flag.Bool("blas", false, "also time single-thread Accelerate with native FP32 operands")
	flag.Parse()
	if *phase == "profile" {
		if (*set != "linear" && *set != "rescue" && *set != "routing" && *set != "patch") || flag.NArg() != 0 || *only != "." || *which != "" || *blas {
			panic("profile requires a complete linear, rescue, routing or patch input set")
		}
		if *set == "patch" {
			patchProfile(os.Stdout)
		} else if *set == "routing" {
			routingProfile(os.Stdout)
		} else if *set == "rescue" {
			rescueProfile(os.Stdout)
		} else {
			linearProfile(os.Stdout)
		}
		return
	}
	if flag.NArg() != 0 || !slices.Contains([]string{"verify", "mul", "pack"}, *phase) || *series < 1 || *pairs < 1 || *target < time.Microsecond || *probe < time.Microsecond {
		panic("invalid schedule")
	}
	stop := single.Start()
	defer stop()
	seed := uint64(2026122807)
	if *set == "cover" || *set == "cover4" {
		seed = 2026122909
	}
	if *set == "edgerule" || *set == "edgerule4" {
		seed = 2026122911
	}
	if *set == "fringe" || *set == "fringe4" {
		seed = 2026122913
	}
	if *set == "together" || *set == "together4" {
		seed = 2026122919
	}
	if *set == "rescue" {
		seed = rescueSeed
	}
	if *set == "patch" {
		seed = patchSeed
	}
	if *set == "classify" && (*phase == "mul" || *only != "." || *which != "" || *blas) {
		panic("classify requires its full verify or pack schedule")
	}
	if *set == "routing" || *set == "classify" {
		seed = routingSeed
	}
	if *set == "linear" {
		seed = linearSeed
	}
	if *set == "confirm" {
		seed = 2026122857
	}
	keep := regexp.MustCompile(*only)
	fmt.Fprintf(os.Stderr, "set=%s phase=%s series=%d pairs=%d target=%s probe=%s go=%s os=%s arch=%s procs=%d\n", *set, *phase, *series, *pairs, *target, *probe, runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))
	if *set == "burst" {
		if *only != "." || *which != "" || *blas {
			panic("burst uses its complete fixed schedule")
		}
		runBursts(*phase, seed, *series, *pairs, *target, *probe)
		return
	}
	if *set == "fold" {
		if *only != "." || *which != "" || *blas {
			panic("fold uses its complete fixed schedule")
		}
		runFolds(*phase, seed, *series, *pairs, *target, *probe)
		return
	}
	if *set == "positions" {
		if *only != "." || *which != "" || *blas {
			panic("positions uses its complete fixed schedule")
		}
		runPositions(*phase, seed, *series, *pairs, *target, *probe)
		return
	}
	out := single.NewOutput(os.Stdout, "case", "band", "m", "k", "n", "seed", "order_seed", "series", "phase", "per_rep", "left_B", "work_B", "sha256")
	cases := cases(*set)
	order := rand.New(rand.NewPCG(*series, seed)).Perm(len(cases))
	done := 0
	for _, ix := range order {
		s := cases[ix]
		if !keep.MatchString(s.id()) {
			continue
		}
		x := makeInput(s, seed)
		list := methods(s, *blas)
		if *set == "classify" {
			list = classificationNames
		}
		if *which != "" {
			list = strings.Split(*which, ",")
		}
		impl := map[string]*engine{}
		var group []single.Method
		for _, name := range list {
			if _, ok := impl[name]; ok {
				panic("duplicate method")
			}
			e := scheduledEngine(x, name, impl)
			impl[name] = e
			e.verify(x)
			if *phase != "verify" {
				method := e.method(*phase)
				if *set == "classify" && !strings.HasPrefix(name, "pack") {
					// A scan allocates at most a rounded-up group bitmap.
					// Avoid very short batches for early rejections.
					method.Cap = (24 << 20) / (32 + (s.m/10+7)/8)
				}
				group = append(group, method)
			}
		}
		units := rights
		if *phase == "pack" {
			units = 1
		}
		sequence := *series*971 + uint64(ix)
		if *phase != "verify" {
			sch := single.Schedule{Pairs: *pairs, Target: *target, Probe: *probe, Seed: sequence}
			sch.Run(group, func(sample single.Sample) {
				e := impl[sample.Method]
				out.Add(sample, s.id(), s.band, s.m, s.k, s.n, seed, sequence, *series, *phase, units, e.left, e.scratch, x.digest)
			})
			for _, name := range list {
				impl[name].verify(x)
			}
			out.Flush()
		}
		done++
	}
	if done == 0 {
		panic("no matching cases")
	}
	fmt.Fprintln(os.Stderr, "verified", done, "cases")
}
