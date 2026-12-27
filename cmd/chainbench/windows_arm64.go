//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func windowTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), mode string) []trial {
	if mode == "row-width" || mode == "row-width-pack" {
		return widthTrials(p, dst, cols, dense, add, mode == "row-width-pack")
	}
	if mode == "row-repair" || mode == "row-repair-pack" {
		return repairTrials(p, dst, cols, dense, add, mode == "row-repair-pack")
	}
	if mode == "row-join" || mode == "row-join-pack" {
		return joinTrials(p, dst, cols, dense, add, mode == "row-join-pack")
	}
	if mode == "row-residue" || mode == "row-residue-pack" {
		return residueTrials(p, dst, cols, dense, add, mode == "row-residue-pack")
	}
	if mode == "row-emit" || mode == "row-emit-pack" {
		return emitTrials(p, dst, cols, dense, add, mode == "row-emit-pack")
	}
	if mode == "row-mobility" || mode == "row-mobility-pack" {
		return mobilityTrials(p, dst, cols, dense, add, mode == "row-mobility-pack")
	}
	if mode == "row-spans" || mode == "row-spans-pack" {
		return spansTrials(p, dst, cols, dense, add, mode == "row-spans-pack")
	}
	if mode == "row-verified" || mode == "row-verified-pack" {
		return verifiedTrials(p, dst, cols, dense, add, mode == "row-verified-pack")
	}
	if mode == "row-holes" || mode == "row-holes-pack" {
		return holeTrials(p, dst, cols, dense, add, mode == "row-holes-pack")
	}
	if mode == "row-projection" || mode == "row-projection-pack" {
		return projectionTrials(p, dst, cols, dense, add, mode == "row-projection-pack")
	}
	m, k := p.m, p.k
	checked := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	specs := []seriesPlan{
		{name: "circle2", build: func() method4.Plan {
			q, err := indexpanel.PackCircle(cols, m, k, 16, true)
			if err != nil {
				panic(err)
			}
			return q.Schedule(1)
		}},
		{name: "radius", build: func() method4.Plan { return checked(indexpanel.PackRadiusVector(cols, m, k, 16)) }},
		{name: "shape4", build: func() method4.Plan { return checked(indexpanel.PackShapes(cols, m, k, 16)) }},
	}
	rounded := mode == "row-rounded" || mode == "row-rounded-pack"
	scalar := mode == "row-gpr" || mode == "row-wrap" || rounded
	stream := mode == "row-bitstream" || mode == "row-bitstream-pack"
	pivot := mode == "row-pivot" || mode == "row-pivot-pack"
	few := mode == "row-few" || mode == "row-few-pack"
	if mode == "row-union" || mode == "row-union-pack" || few || pivot || stream || scalar {
		specs = selectPlans(specs, "shape4")
		specs = append(specs, seriesPlan{name: "slimdense", build: func() method4.Plan { return checked(indexpanel.PackUnionDense(cols, m, k, 16)) }})
		for i, name := range []string{"union3", "union4", "union5"} {
			specs = append(specs, seriesPlan{name: name, build: func() method4.Plan { return checked(indexpanel.PackUnion(cols, m, k, 16, 3+i)) }})
		}
		if pivot || stream || scalar {
			for i, name := range []string{"pivot3", "pivot4", "pivot5", "digits3", "digits4", "digits5", "half3", "half4", "half5"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackPivot(cols, m, k, 16, 3+i%3, indexpanel.PivotMode(i/3)))
				}})
			}
		}
		if scalar {
			specs = selectPlans(specs, "shape4", "slimdense", "pivot3", "pivot4", "pivot5", "digits3", "digits4", "digits5", "half3", "half4", "half5")
			for i, name := range []string{"gpr3", "gpr4", "gpr5", "inv3", "inv4", "inv5"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackNativeDigits(cols, m, k, 16, 3+i%3, indexpanel.PivotMode(1+i/3)))
				}})
			}
		}
		if rounded {
			if !indexpanel.RoundedRDMAvailable() {
				panic("row-rounded requires FEAT_RDM for the fused comparison")
			}
			specs = selectPlans(specs, "shape4", "slimdense", "pivot3", "pivot4", "pivot5", "inv3", "inv4", "inv5")
			for i, name := range []string{"linear3", "linear4", "linear5", "round3", "round4", "round5", "rdm3", "rdm4", "rdm5", "twins3", "twins4", "twins5", "ring3", "ring4", "ring5"} {
				if mode == "row-rounded-pack" && i/3 == 1 {
					continue
				}
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackRounded(cols, m, k, 16, 3+i%3, indexpanel.RoundedMode(i/3)))
				}})
			}
		}
		if mode == "row-wrap" {
			specs = selectPlans(specs, "shape4", "slimdense", "pivot3", "pivot4", "pivot5", "half3", "half4", "half5", "inv3", "inv4", "inv5")
			for i, name := range []string{"wrap3", "wrap4", "wrap5", "center3", "center4", "center5"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackWrapped(cols, m, k, 16, 3+i%3, i >= 3))
				}})
			}
		}
		if stream {
			specs = selectPlans(specs, "shape4", "slimdense", "pivot3", "pivot4", "pivot5")
			for i, name := range []string{"word3", "word4", "word5", "bits3", "bits4", "bits5"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackMaskStream(cols, m, k, 16, 3+i%3, i >= 3))
				}})
			}
		}
		if few {
			specs = append(specs,
				seriesPlan{name: "win6", build: func() method4.Plan { return checked(indexpanel.PackWindow(cols, m, k, 16, 6)) }},
				seriesPlan{name: "rank6", build: func() method4.Plan { return checked(indexpanel.PackFold(cols, m, k, 16, 4, true)) }},
				seriesPlan{name: "rank5", build: func() method4.Plan { return checked(indexpanel.PackOffsets(cols, m, k, 16, indexpanel.Rank5)) }},
				seriesPlan{name: "used5", build: func() method4.Plan { return checked(indexpanel.PackUsedRanks(cols, m, k, 16)) }},
				seriesPlan{name: "active6", build: func() method4.Plan { return checked(indexpanel.PackActivePhases(cols, m, k, 16)) }})
			for i, name := range []string{"few1", "few4"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan { return checked(indexpanel.PackFewPhases(cols, m, k, 16, 1+3*i)) }})
			}
		}
		if mode == "row-union-pack" || mode == "row-few-pack" || mode == "row-pivot-pack" || mode == "row-bitstream-pack" || mode == "row-rounded-pack" {
			return setupBandTrials(p, dst, specs)
		}
		add("dense", dense(), nil)
		dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
		add("direct16", dir, err)
		for _, s := range specs {
			add(s.name, s.build(), nil)
		}
		return nil
	}
	for i, label := range []string{"win8", "win6", "win4"} {
		specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
			return checked(indexpanel.PackWindow(cols, m, k, 16, 8-2*i))
		}})
	}
	phases := mode == "row-phases" || mode == "row-phase-pack"
	used := mode == "row-used" || mode == "row-used-pack" || phases
	offsets := mode == "row-offsets" || mode == "row-offset-pack" || used
	if mode == "row-rivals" || mode == "row-rival-pack" || offsets {
		specs = specs[1:]
		fold := func(label string, q int, direct bool) {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				return checked(indexpanel.PackFold(cols, m, k, 16, q, direct))
			}})
		}
		fold("block8", 0, false)
		for i, label := range []string{"zip4", "carry4"} {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				return checked(indexpanel.PackZip(cols, m, k, 16, i == 1))
			}})
		}
		fold("fold3", 3, false)
		fold("fold4", 4, false)
		fold("fold5", 5, false)
		fold("rank6", 4, true)
		if offsets {
			specs = selectPlans(specs, "shape4", "win6", "carry4", "block8", "fold3", "fold4", "fold5", "rank6")
			for i, label := range []string{"stride7", "stride9", "stride5", "rank5", "rank5pad"} {
				specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
					return checked(indexpanel.PackOffsets(cols, m, k, 16, indexpanel.OffsetMode(i)))
				}})
			}
		}
		if used {
			specs = selectPlans(specs, "shape4", "win6", "carry4", "stride5", "stride7", "rank6", "rank5")
			specs = append(specs, seriesPlan{name: "used5", build: func() method4.Plan {
				return checked(indexpanel.PackUsedRanks(cols, m, k, 16))
			}})
			for i, name := range []string{"arc24", "arc25"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackArc(cols, m, k, 16, 24+i))
				}})
			}
		}
		if phases {
			specs = selectPlans(specs, "shape4", "win6", "stride5", "rank6", "rank5", "used5")
			for i, name := range []string{"resident6", "stream6", "plane6", "five6", "queue6"} {
				specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
					return checked(indexpanel.PackPhases(cols, m, k, 16, indexpanel.PhaseMode(i)))
				}})
			}
			specs = append(specs, seriesPlan{name: "active6", build: func() method4.Plan {
				return checked(indexpanel.PackActivePhases(cols, m, k, 16))
			}})
		}
		if mode == "row-rival-pack" || mode == "row-offset-pack" || mode == "row-used-pack" || mode == "row-phase-pack" {
			return setupBandTrials(p, dst, specs)
		}
		add("dense", dense(), nil)
		dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
		add("direct16", dir, err)
		for _, s := range specs {
			add(s.name, s.build(), nil)
		}
		return nil
	}
	if mode == "row-window-pack" {
		return setupBandTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", dir, err)
	local, err := indexpanel.PackQuotaVector(cols, m, k, 16)
	add("local6", local, err)
	for _, s := range specs[:3] {
		add(s.name, s.build(), nil)
	}
	tri, err := indexpanel.PackTriples(cols, m, k, 16, 7)
	add("triple7", tri, err)
	for _, s := range specs[3:] {
		add(s.name, s.build(), nil)
	}
	return nil
}

func selectPlans(specs []seriesPlan, names ...string) []seriesPlan {
	byName := make(map[string]seriesPlan, len(specs))
	for _, spec := range specs {
		byName[spec.name] = spec
	}
	out := make([]seriesPlan, 0, len(names))
	for _, name := range names {
		spec, ok := byName[name]
		if !ok {
			panic("missing plan " + name)
		}
		out = append(out, spec)
	}
	return out
}
