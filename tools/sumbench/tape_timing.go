package main

import (
	"encoding/csv"
	"fmt"
	"os"

	"fmatrix/factorgrid"
	"fmatrix/rowsum"
)

var tapeVariants = matchedVariants{tapeRecipes, tapePlan, "binary"}

func tapeRecipes(d sample) []string {
	return append(recipes(d), "tree", "stream", "stream-price",
		"binary", "binary-scalar", "fold", "trim", "runs", "stages", "rings", "carry", "first", "grown", "grown-runs")
}

// All controls start with the same signed-byte matrix. Meanings of
// payload and retained storage are unchanged from the earlier studies.
// Coefficient table entries count as payload in addition to indices.
func tapePlan(d sample, name string, n int) plan {
	var mode factorgrid.MergeTapeMode
	switch name {
	case "stream", "stream-price":
		var p *rowsum.Stream
		var e error
		var additions, mults int
		if name == "stream" {
			var t rowsum.Stats
			p, t, e = rowsum.CompileStream(d.a, d.m, d.k, rowsum.Options{})
			additions, mults = t.Additions, t.Multiplies
		} else {
			var t rowsum.PricedStats
			options := rowsum.PricedOptions{Prices: rowsum.Prices{Add: 1, Shared: 2}, Budget: 1 << 22}
			p, t, e = rowsum.CompilePriced(d.a, d.m, d.k, options)
			additions, mults = t.Additions, t.Base.Multiplies
		}
		die(e)
		return plan{mul: p.Mul, adds: additions, muls: mults, words: p.WorkLen(1),
			payload: p.PayloadBytes(), retained: p.RetainedBytes()}
	case "binary", "binary-scalar", "grown", "first", "rings", "carry":
		mode = factorgrid.MergeBinaryTape
	case "fold":
		mode = factorgrid.MergeFoldTape
	case "trim":
		mode = factorgrid.MergeTrimTape
	case "runs", "grown-runs":
		mode = factorgrid.MergeRunTape
	case "stages":
		mode = factorgrid.MergeStageTape
	default:
		return mergePlan(d, name)
	}
	var base *factorgrid.MergeTree
	if name == "grown" || name == "grown-runs" {
		var err error
		opt := factorgrid.MergeSearchOptions{Gates: 2 * len(d.a)}
		base, _, err = factorgrid.CompileMergeGrowth(sparseTerms(d), d.m, d.k, 4, opt)
		die(err)
	} else {
		_, base = mergeCompiled(d, "tree")
	}
	if name == "rings" {
		p, e := base.Rings()
		die(e)
		t := p.Stats()
		return plan{mul: p.Mul, adds: t.Additions, muls: t.Multiplies, words: p.WorkLenFor(n),
			fixed: true, payload: uint64(t.IndexBytes + 8*t.Coefficients), retained: p.RetainedBytes()}
	}
	if name == "carry" {
		p, e := base.Carry()
		die(e)
		t := p.Stats()
		return plan{mul: p.Mul, adds: t.Additions, muls: t.Multiplies, words: p.WorkLenFor(n),
			fixed: true, payload: uint64(t.IndexBytes + 8*t.Coefficients), retained: p.RetainedBytes()}
	}
	if name == "first" {
		p, e := base.FirstUse()
		die(e)
		t := p.Stats()
		return plan{mul: p.MulDirect, adds: t.Additions, muls: t.Multiplies, words: p.DirectWorkLen(),
			fixed: true, payload: uint64(t.IndexBytes + 8*t.Coefficients), retained: p.RetainedBytes()}
	}
	p, e := base.Tape(mode)
	die(e)
	t := p.Stats()
	words := p.WorkLenFor(n)
	if name == "binary-scalar" {
		words = p.WorkLen()
	}
	return plan{mul: p.Mul, adds: t.Additions, muls: t.Multiplies, words: words, fixed: true,
		payload: uint64(t.IndexBytes + 8*t.Coefficients), retained: p.RetainedBytes()}
}

func tapeCounts(data []sample) {
	w := csv.NewWriter(os.Stdout)
	record(w, "case", "group", "m", "k", "nnz", "method", "adds", "muls", "payload_B", "retained_B", "work1_B", "work4_B")
	for _, d := range data {
		nnz := 0
		for _, v := range d.a {
			if v != 0 {
				nnz++
			}
		}
		a, b := queries(d, 1), queries(d, 4)
		for _, name := range tapeRecipes(d) {
			p, q := tapePlan(d, name, 1), tapePlan(d, name, 4)
			a.method(name, p)
			b.method(name, q)
			check(p.adds == q.adds && p.muls == q.muls && p.payload == q.payload && p.retained == q.retained && p.payload <= p.retained, name+" tape counts")
			words := q.words
			if !q.fixed {
				words *= 4
			}
			record(w, d.name, d.group, d.m, d.k, nnz, name, p.adds, p.muls, p.payload, p.retained, 8*p.words, 8*words)
		}
		w.Flush()
		die(w.Error())
		fmt.Fprintln(os.Stderr, "verified tape", d.name)
	}
}
