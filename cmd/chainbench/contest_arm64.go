//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
	"slices"
)

// Keep the three-byte CSR assembly control on the M2.
type threeByte struct{ *blockdot.CSR3 }

func (t threeByte) WorkLen4() int { return 0 }
func (t threeByte) Mul4(dst []int32, b []int8, _ []uint32) error {
	return t.CSR3.Mul4(dst, b)
}

func contestMethods(p *problem, dst []int32, mode string) []trial {
	if p.count != 1 || p.n != 4 || (p.k%4 != 0 && mode != "row-overlay" && mode != "row-overlay-pack" && mode != "row-shelf" && mode != "row-shelf-pack" && mode != "row-mirror" && mode != "row-mirror-pack" && mode != "row-colex" && mode != "row-colex-pack" && mode != "row-partial" && mode != "row-partial-pack" && mode != "row-routes" && mode != "row-routes-pack" && mode != "row-paint" && mode != "row-paint-pack" && mode != "row-fence" && mode != "row-fence-pack" && mode != "row-priced" && mode != "row-priced-pack" && mode != "row-translate" && mode != "row-translate-pack") {
		panic("contest requires one aligned four-column product")
	}
	if mode == "row-shared" {
		return sharedTrials(p, dst, rowPlans, []string{"span", "natural", "tuned", "balanced", "min-a32"})
	}
	var trials []trial
	add := func(name string, q method4.Plan, err error) {
		if err != nil {
			panic(name + ": " + err.Error())
		}
		words := q.WorkLen4()
		w := make([]uint32, words+1)
		run := func() {
			if err := q.Mul4(dst, p.b, w[:words:words]); err != nil {
				panic(err)
			}
		}
		check := func() {
			for i, v := range p.want {
				dst[i] = ^v
			}
			for i := range w {
				w[i] = 0x761ede33
			}
			run()
			if w[words] != 0x761ede33 {
				panic(name + " work buffer overrun")
			}
			verify(p, dst, 0, name)
		}
		trials = append(trials, trial{method: single.Method{Name: name, Run: run}, check: check, left: q.Bytes(), work: 4 * int64(words)})
	}
	if mode == "row-pack" || mode == "row-24" {
		// Reuse exactly the same plans, conversions and run functions as
		// the longer test, timing just these short groups separately.
		for _, t := range compactTrials(p, dst, add, "row-locality") {
			switch t.method.Name {
			case "setup-quota6", "setup-local6", "setup-vector6":
				if mode == "row-pack" {
					trials = append(trials, t)
				}
			case "dense-24", "direct16-24", "quota6-24", "vector6-24":
				if mode == "row-24" {
					trials = append(trials, t)
				}
			}
		}
		return trials
	}
	if mode == "row-states" || mode == "row-states-pack" {
		extra := stateTrials(p, dst, add, mode == "row-states-pack")
		return append(trials, extra...)
	}
	if mode == "row-lineage" || mode == "row-lineage-pack" {
		extra := lineageTrials(p, dst, add, mode == "row-lineage-pack")
		return append(trials, extra...)
	}
	if mode == "row-code16" || mode == "row-code16-pack" {
		extra := code16Trials(p, dst, add, mode == "row-code16-pack")
		return append(trials, extra...)
	}
	if mode == "row-suffix" || mode == "row-suffix-pack" {
		extra := suffixTrials(p, dst, add, mode == "row-suffix-pack")
		return append(trials, extra...)
	}
	if mode == "row-blockfix" || mode == "row-blockfix-pack" {
		extra := blockfixTrials(p, dst, add, mode == "row-blockfix-pack")
		return append(trials, extra...)
	}
	if mode == "row-compactcut-pack" || mode == "row-listcut-pack" {
		return append(trials, compactCutTrials(p, dst, mode == "row-listcut-pack")...)
	}
	if mode == "row-ragged" || mode == "row-ragged-pack" {
		extra := raggedTrials(p, dst, add, mode == "row-ragged-pack")
		return append(trials, extra...)
	}
	if mode == "row-tail" || mode == "row-tail-pack" {
		extra := tailTrials(p, dst, add, mode == "row-tail-pack")
		return append(trials, extra...)
	}
	if mode == "row-translate" || mode == "row-translate-pack" {
		extra := translateTrials(p, dst, add, mode == "row-translate-pack")
		return append(trials, extra...)
	}
	if mode == "row-priced" || mode == "row-priced-pack" {
		extra := pricedTrials(p, dst, add, mode == "row-priced-pack")
		return append(trials, extra...)
	}
	if mode == "row-fence" || mode == "row-fence-pack" {
		extra := fenceTrials(p, dst, add, mode == "row-fence-pack")
		return append(trials, extra...)
	}
	if mode == "row-paint" || mode == "row-paint-pack" {
		extra := paintTrials(p, dst, add, mode == "row-paint-pack")
		return append(trials, extra...)
	}
	if mode == "row-routes" || mode == "row-routes-pack" {
		extra := routesTrials(p, dst, add, mode == "row-routes-pack")
		return append(trials, extra...)
	}
	if mode == "row-partial" || mode == "row-partial-pack" {
		extra := partialTrials(p, dst, add, mode == "row-partial-pack")
		return append(trials, extra...)
	}
	if mode == "row-colex" || mode == "row-colex-pack" {
		extra := colexTrials(p, dst, add, mode == "row-colex-pack")
		return append(trials, extra...)
	}
	if mode == "row-mirror" || mode == "row-mirror-pack" {
		extra := mirrorTrials(p, dst, add, mode == "row-mirror-pack")
		return append(trials, extra...)
	}
	if mode == "row-shelf" || mode == "row-shelf-pack" {
		extra := shelfTrials(p, dst, add, mode == "row-shelf-pack")
		return append(trials, extra...)
	}
	if mode == "row-overlay" || mode == "row-overlay-pack" {
		extra := overlayTrials(p, dst, add, mode == "row-overlay-pack")
		return append(trials, extra...)
	}
	if mode == "row-streams" || mode == "row-streams-pack" {
		extra := streamTrials(p, dst, add, mode == "row-streams-pack")
		return append(trials, extra...)
	}
	if mode == "row-biaxis" || mode == "row-biaxis-pack" || mode == "row-biguard-pack" {
		extra := biaxisTrials(p, dst, add, mode != "row-biaxis", mode == "row-biguard-pack")
		return append(trials, extra...)
	}
	if mode == "row-inside" || mode == "row-inside-pack" {
		extra := insideTrials(p, dst, add, mode == "row-inside-pack")
		return append(trials, extra...)
	}
	if mode == "row-fold-pack" {
		return append(trials, foldTrials(p, dst)...)
	}
	if mode == "row-radix" || mode == "row-radix-pack" {
		extra := radixTrials(p, dst, add, mode == "row-radix-pack")
		return append(trials, extra...)
	}
	if mode == "row-axis" || mode == "row-axis-pack" {
		extra := axisTrials(p, dst, add, mode == "row-axis-pack")
		return append(trials, extra...)
	}
	if mode == "row-digits" || mode == "row-digits-pack" {
		extra := digitsTrials(p, dst, add, mode == "row-digits-pack")
		return append(trials, extra...)
	}
	if mode == "row-cartesian" || mode == "row-cartesian-pack" {
		extra := cartesianTrials(p, dst, add, mode == "row-cartesian-pack")
		return append(trials, extra...)
	}
	if mode == "row-livecut" || mode == "row-livecut-pack" {
		extra := livecutTrials(p, dst, add, mode == "row-livecut-pack")
		return append(trials, extra...)
	}
	if mode == "row-recut" || mode == "row-recut-pack" {
		extra := recutTrials(p, dst, add, mode == "row-recut-pack")
		return append(trials, extra...)
	}
	if mode == "row-coltree" || mode == "row-coltree-pack" {
		extra := cutsTrials(p, dst, add, mode == "row-coltree-pack")
		return append(trials, extra...)
	}
	if slices.Contains(compactModes, mode) {
		extra := compactTrials(p, dst, add, mode)
		return append(trials, extra...)
	}
	if mode == "row-groups" {
		for _, name := range []string{"dense", "ones-or-csr"} {
			q, err := method4.Prepare(name, p.a, p.m, p.k)
			add(name, q, err)
		}
		x, err := indexpanel.CompareColumns(p.a, p.m, p.k)
		add("direct8", x.Direct, err)
		add("panel-four", x.Plain4, nil)
		add("panel-byte", x.Plain8, nil)
		add("group-four", x.Group4, nil)
		add("group-byte", x.Group8, nil)
		add("smaller", x.Smaller, nil)
		return trials
	}
	var parts []trial
	names := method4.Names[:]
	if mode == "row-public" {
		names = []string{"dense", "csr", "ones-or-csr", "right-paired-8"}
		parts = sharedTrials(p, dst, rowPlans, []string{"span", "natural", "tuned", "selected"})
	} else if mode == "row-order" {
		parts = orderTrials(p, dst, add)
		names = nil
	} else if mode == "scans" {
		names = method4.ScanNames[:]
	} else if mode == "rebase" {
		names = method4.RebaseNames[:]
	} else if mode == "raw" {
		names = method4.RawNames[:]
	} else if mode == "joint" {
		names = method4.JointNames[:]
	} else if mode == "scale" {
		names = method4.ScaleNames[:]
	} else if mode == "cut" {
		names = method4.CutNames[:]
	} else if mode == "share" {
		names = method4.ShareNames[:]
	} else if mode == "price" {
		names = method4.PriceNames[:]
	} else if mode == "offers" {
		names = method4.OfferNames[:]
	} else if mode == "bag" {
		names = method4.BagNames[:]
	} else if mode == "mixbag" {
		names = method4.MixBagNames[:]
	} else if mode == "guard" {
		names = method4.GuardNames[:]
	} else if mode == "cursor" {
		names = append(append([]string{}, method4.CursorNames[:method4.CursorCommonCount]...), "base-8", "local-chain")
	}
	for _, name := range names {
		q, err := method4.Prepare(name, p.a, p.m, p.k)
		add(name, q, err)
	}
	t, err := blockdot.PackCSR3(p.a, p.m, p.k)
	add("csr3", threeByte{t}, err)
	if mode == "row-public" {
		d, err := indexpanel.PackDirect(p.a, p.m, p.k)
		add("direct8", d, err)
		for _, v := range []struct {
			name string
			rule indexpanel.Strategy
		}{
			{"panel-longest", indexpanel.Longest}, {"panel-byte", indexpanel.Bytes}, {"panel-four", indexpanel.Minimum},
		} {
			q, err := indexpanel.Pack(p.a, p.m, p.k, v.rule)
			add(v.name, q, err)
		}
	}
	return append(trials, parts...)
}
