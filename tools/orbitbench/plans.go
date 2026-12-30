package main

import "fmatrix/orbit"

type product interface {
	WorkLen(width int) int
	RetainedBytes() uint64
	Mul(y, x []int64, width int, work []int64) error
}
type counted interface{ Operations() (products, adds int) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func (a instance) small() bool { return a.cohort != "basis" && a.cohort != "parity" }

func roster(a instance) []string {
	names := []string{"dense", "csr", "ddc4zero", "path", "hamming", "signed", "refit", "packed", "unit", "guess"}
	if a.K <= 256 {
		names = append(names, "exact")
	}
	if a.small() {
		names = append(names, "dense8", "csc")
	}
	if a.cohort == "public" {
		names = append(names, "binary", "stream")
	}
	if a.cohort == "basis" || a.cohort == "parity" || a.Family == "control" {
		names = append(names, "blind")
	}
	if a.cohort == "basis" {
		names = append(names, "groups", "basis")
	} else if len(a.Labels) > 0 {
		names = append(names, "known")
	}
	return names
}

func compile(a instance, name string) product {
	// Share the search parameters, not the precomputed results.
	// A measured setup starts from scratch on every call.
	m, k := a.M, a.K
	opt := orbit.Options{Search: orbit.Refit, Objective: orbit.Arithmetic, Seed: 52101}
	unit := orbit.UnitOptions{Search: orbit.Refit, Seed: 52101}
	switch name {
	case "hamming", "signed":
		opt.NoSigns = name == "hamming"
		if k <= 256 {
			opt.Search = orbit.Exact
		}
		p, e := orbit.CompileGroups(a.A, m, k, nil, 0, opt)
		must(e)
		return p.Pack()
	case "refit", "packed":
		p, e := orbit.Compile(a.A, m, k, opt)
		must(e)
		if name == "packed" {
			return p.Pack()
		}
		return p
	case "unit", "exact", "known", "guess":
		var labels []int
		g := 1
		switch name {
		case "exact":
			unit.Search = orbit.Exact
		case "known":
			labels = a.Labels
			g = 4
		case "guess":
			q, _, e := orbit.Discover(a.A, m, k, false, 32)
			must(e)
			labels = q.Labels
			g = q.Groups
		}
		p, e := orbit.CompileUnits(a.A, m, k, labels, g, unit)
		must(e)
		return p
	case "blind":
		// The same fixed budget is used even on uncorrupted matrices and
		// negative controls. It affects estimation, not the exact answer.
		p, e := orbit.CompileBlind(a.A, m, k, 1)
		must(e)
		return p
	case "groups":
		opt.Search = orbit.Exact
		p, e := orbit.CompileGroups(a.A, m, k, a.Labels, 4*a.q, opt)
		must(e)
		return p
	case "basis":
		opt.Search = orbit.Exact
		p, e := orbit.CompileGroupSubbasis(a.A, m, k, a.Labels, 4*a.q, a.basis, 2, opt)
		must(e)
		return p
	default:
		return control(a, name)
	}
}
