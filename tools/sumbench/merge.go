package main

import (
	"encoding/csv"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"

	"fmatrix/factorgrid"
)

// Place a short binary code at the beginning of each chunk, then
// a gap. Use different code words on the two halves of the inputs.
// With diagonal=true the full matrix is the identity modulo 2.
func mergeCode(r, chunk int, diagonal bool) sample {
	q := 1 << r
	n := chunk * q
	family := "code"
	if diagonal {
		family = "regular"
	}
	a := make([]int8, n*n)
	for j := range n {
		x := j % q
		for i := range n {
			w := x
			if i >= n/2 {
				w = (w + j/q) % q
			}
			h := i % chunk
			bit := 0
			if h < r {
				bit = w >> h & 1
			}
			v := 1 + 2*bit
			if diagonal {
				v++
				if i == j {
					v++
				}
			} else if j < bits.Len(uint(n-1)) {
				v += i >> j & 1
			}
			a[j*n+i] = int8(v)
		}
	}
	return sample{fmt.Sprintf("%s-%03d", family, n), family, a, n, n, false}
}

func mergeExamples() []sample {
	return []sample{mergeCode(2, 4, false), mergeCode(3, 8, false), mergeCode(4, 16, false), mergeCode(4, 8, true)}
}

// Randomize row identities separately in every column. Keep all
// per-column histograms, including the frequency of zero.
func mergeNull(d sample) sample {
	rng := rand.New(rand.NewPCG(32901, uint64(d.m)))
	a := append([]int8(nil), d.a...)
	for i := range d.k {
		rng.Shuffle(d.m, func(j, k int) {
			x, y := j*d.k+i, k*d.k+i
			a[x], a[y] = a[y], a[x]
		})
	}
	d.name = "null-" + d.name
	d.group = "null-" + d.group
	d.a = a
	return d
}

func mergePlan(d sample, name string) plan {
	p, _ := mergeCompiled(d, name)
	return p
}

func mergeRecipes(d sample) []string {
	names := []string{"tree", "sparse-tree", "cores", "waves", "guard", "greedy", "half", "chain", "byrow", "guard-rows"}
	return append(names, recipes(d)...)
}

func mergeCompiled(d sample, name string) (plan, *factorgrid.MergeTree) {
	opt := factorgrid.MergeOptions{Gates: 2 * len(d.a)}
	switch name {
	case "tree":
		opt.Mode = factorgrid.MergeIntervals
	case "waves":
		opt.Mode = factorgrid.MergeWaves
	case "cores":
		opt.Mode = factorgrid.MergeCores
	case "guard", "guard-rows":
		opt.Mode = factorgrid.MergeGuarded
		opt.ByRows = name == "guard-rows"
	case "greedy":
		opt.Mode = factorgrid.MergeGreedy
	case "chain":
		opt.Mode = factorgrid.MergePrefix
	case "half":
	case "byrow":
		opt.ByRows = true
	case "sparse-tree":
		opt.Mode = factorgrid.MergeIntervals
	default:
		return compile(d, name), nil
	}
	var p *factorgrid.MergeTree
	var err error
	if name == "sparse-tree" {
		var nz []factorgrid.MergeTerm
		for j, v := range d.a {
			if v != 0 {
				nz = append(nz, factorgrid.MergeTerm{Row: j / d.k, Col: j % d.k, Value: int64(v)})
			}
		}
		p, err = factorgrid.CompileMergeSparse(nz, d.m, d.k, opt)
	} else {
		a := make([]int64, len(d.a))
		for j, v := range d.a {
			a[j] = int64(v)
		}
		p, err = factorgrid.CompileMerge(a, d.m, d.k, opt)
	}
	die(err)
	stats := p.Stats()
	return plan{mul: p.Mul, adds: stats.Additions, muls: stats.Multiplies, words: p.WorkLen(), fixed: true,
		payload: uint64(stats.IndexBytes + 8*stats.Coefficients), retained: p.RetainedBytes()}, p
}

func mergeCountData(which, dir string) []sample {
	var all []sample
	if which == "generated" || which == "all" {
		all = append(generated(), mergeExamples()...)
	}
	if which == "public" || which == "all" {
		for _, s := range public(dir) {
			all = append(all, s, mergeNull(s))
		}
	}
	check(len(all) > 0, "invalid data")
	return all
}

func mergeCounts(data []sample) {
	w := csv.NewWriter(os.Stdout)
	record(w, "case", "group", "m", "k", "nnz", "method", "adds", "muls", "payload_B", "retained_B", "work1_B", "mandatory", "lower", "active", "cores", "widest", "split_checks")
	for _, d := range data {
		nnz := 0
		for _, v := range d.a {
			if v != 0 {
				nnz++
			}
		}
		right := []batch{queries(d, 1), queries(d, 4)}
		var best, chain plan
		for _, name := range mergeRecipes(d) {
			p, z := mergeCompiled(d, name)
			for _, q := range right {
				q.method(name, p)
			}
			switch name {
			case "tree":
				best = p
			case "chain":
				chain = p
			case "prefix":
				check(p.adds == chain.adds && p.muls == chain.muls, d.name+" prefix price")
			case "sparse-tree", "cores", "waves":
				check(p.adds == best.adds && p.muls == best.muls, d.name+" sparse price")
			case "half", "greedy", "trie", "guard":
				check(p.adds >= best.adds && p.muls == best.muls, d.name+" tree minimum")
			}
			check(p.retained >= p.payload, d.name+" retained size")
			var base, lower, active, pieces, widest, splits any
			base, lower, active, pieces, widest, splits = "", "", "", "", "", ""
			if b, l, ok := z.GuardBounds(); ok {
				check(0 <= b && b <= l && l <= p.adds, d.name+" guard bounds")
				if name == "guard" {
					check(l <= best.adds && (b == l) == (b == best.adds), d.name+" floor test")
				}
				base, lower = b, l
			}
			if l, ok := z.GreedyBound(); ok {
				check(l <= best.adds && p.adds <= 2*l, d.name+" greedy lower")
				lower = l
			}
			if core, ok := z.CoreStats(); ok {
				active, pieces, widest, splits = core.Active, core.Count, core.Widest, core.Splits
			}
			record(w, d.name, d.group, d.m, d.k, nnz, name, p.adds, p.muls, p.payload, p.retained, 8*p.words, base, lower, active, pieces, widest, splits)
		}
		w.Flush()
		die(w.Error())
		fmt.Fprintln(os.Stderr, "verified", d.name)
	}
}
