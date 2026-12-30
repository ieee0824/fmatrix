// Command orbitbench compares exact integer products, construction
// cost and storage for compressed trees and independent controls.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"fmatrix/internal/benchpair"
	"fmatrix/orbit"
)

func digest(words []int64) string {
	hash := sha256.New()
	var buf [4096]byte
	for len(words) > 0 {
		used := min(len(words), len(buf)/8)
		for i, v := range words[:used] {
			binary.LittleEndian.PutUint64(buf[8*i:], uint64(v))
		}
		_, err := hash.Write(buf[:used*8])
		must(err)
		words = words[used:]
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func counts(out, log io.Writer, input []fixture, only string) {
	csvOut := csv.NewWriter(out)
	must(csvOut.Write([]string{"case", "set", "group", "m", "k", "nnz", "sha256", "method",
		"advice", "multiplications", "additions", "retained_B", "work1_B", "work4_B",
		"residuals", "offsets", "transfers", "nonunit", "both_rows", "fallback", "verified"}))
	done := 0
	it := strconv.Itoa
	for _, s := range input {
		if only != "" && s.name != only {
			continue
		}
		a := s.load()
		if s.name != a.Name || s.family != a.Family || s.m != a.M || s.k != a.K || s.cohort != a.cohort {
			panic("fixture metadata")
		}
		key := digest(a.A)
		nnz := 0
		for _, x := range a.A {
			if x != 0 {
				nnz++
			}
		}
		q := [2]query{queries(a, 1), queries(a, 4)}
		for _, name := range roster(a) {
			p := compile(a, name)
			for i := range q {
				q[i].method(name, p)
			}
			advice := "none"
			switch name {
			case "known", "groups":
				advice = "labels"
			case "basis":
				advice = "basis"
			}
			mul, add := "", ""
			if c, ok := p.(counted); ok {
				x, y := c.Operations()
				mul, add = it(x), it(y)
			}
			row := []string{a.Name, a.cohort, a.Family, it(a.M), it(a.K), it(nnz), key, name, advice, mul, add,
				strconv.FormatUint(p.RetainedBytes(), 10), it(8 * p.WorkLen(1)), it(8 * p.WorkLen(4))}
			fields := make([]string, 6)
			switch r := p.(type) {
			case *orbit.Packed:
				stat := r.Stats()
				fields[0] = it(stat.Residuals)
				fields[1] = it(stat.Offsets)
				fields[2] = it(stat.Transfers)
				fields[3] = it(stat.NonUnits)
				fields[4] = strconv.FormatBool(stat.ResidualRows) + "/" + strconv.FormatBool(stat.OffsetRows)
			case *orbit.BlindPlan:
				fields[5] = strconv.FormatBool(r.Stats().Dense)
			}
			// Count distinct output cells over the four rights and two widths.
			must(csvOut.Write(append(append(row, fields...), it(a.M*benchpair.Changes*5))))
		}
		if digest(a.A) != key {
			panic("mutated input: " + a.Name)
		}
		done++
		fmt.Fprintln(log, done, "/", len(input), a.Name)
		csvOut.Flush()
		must(csvOut.Error())
	}
	if done == 0 {
		panic("no matching matrix")
	}
}

func main() {
	phase := flag.String("phase", "counts", "counts, product, or setup")
	set := flag.String("set", "synthetic", "synthetic, public, weights, parity, basis or all")
	dir := flag.String("fixtures", "build/row-groups-inputs", "public fixture directory")
	cmd := benchpair.Register(flag.CommandLine, 55301)
	flag.Parse()
	if flag.NArg() != 0 {
		panic("unexpected arguments")
	}
	f := cases(*set, *dir)
	if *phase == "counts" {
		if cmd.Audit || cmd.Health != "" || cmd.Smoke || cmd.Width != -1 {
			panic("counts mode does not accept timing options")
		}
		counts(os.Stdout, os.Stderr, f, cmd.Case)
		return
	}
	cmd.Execute(jobs(f, *phase), "unit")
}
