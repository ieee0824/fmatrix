// Command schedulecheck replays both levels of randomization without
// touching the measured inputs or using observed durations.
package main

import (
	"compress/gzip"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
)

type job struct {
	name, group, m, k, n string
	methods              []string
}

func names(header []string, fields ...string) map[string]int {
	idx := make(map[string]int)
	for _, key := range fields {
		j := slices.Index(header, key)
		if j < 0 || slices.Contains(header[j+1:], key) {
			panic("need exactly one " + key)
		}
		idx[key] = j
	}
	return idx
}

func load(r io.Reader, phase string, counts bool) []job {
	rows, e := csv.NewReader(r).ReadAll()
	if e != nil || len(rows) < 2 {
		panic("empty or unreadable roster")
	}
	if phase != "product" && phase != "setup" {
		panic("invalid phase")
	}
	keys := []string{"case", "group", "m", "k", "method"}
	if !counts {
		keys = append(keys, "n")
	}
	ix := names(rows[0], keys...)
	var list []job
	done := map[[2]string]bool{}
	for _, row := range rows[1:] {
		n := "1"
		if !counts {
			n = row[ix["n"]]
		}
		if counts && phase == "setup" {
			n = "0"
		}
		if (n == "0") != (phase == "setup") {
			continue
		}
		key := [2]string{row[ix["case"]], n}
		if !done[key] {
			list = append(list, job{key[0], row[ix["group"]], row[ix["m"]], row[ix["k"]], n, nil})
			done[key] = true
		}
		j := &list[len(list)-1]
		if j.name != key[0] || j.n != n || j.group != row[ix["group"]] || j.m != row[ix["m"]] || j.k != row[ix["k"]] {
			panic("inconsistent roster")
		}
		method := row[ix["method"]]
		if counts && phase == "setup" && method == "dense" {
			continue
		}
		if method == "" || method == "duplicate" || slices.Contains(j.methods, method) {
			panic("bad method")
		}
		j.methods = append(j.methods, method)
	}
	var out []job
	for _, j := range list {
		if counts {
			if slices.Contains(j.methods, "blas") {
				panic("unexpected BLAS in counts")
			}
			j.methods = append(j.methods, "blas")
		}
		if len(j.methods) == 0 {
			panic("no methods")
		}
		j.methods = append(j.methods, "duplicate")
		out = append(out, j)
		if counts && phase == "product" {
			j.n = "4"
			out = append(out, j)
		}
	}
	if len(out) == 0 {
		panic("no matching phase")
	}
	return out
}

func replay(r io.Reader, roster []job, phase string, seed uint64, pairs int) error {
	in := csv.NewReader(r)
	head, e := in.Read()
	if e != nil {
		return e
	}
	fields := []string{"phase", "series", "job", "case", "group", "m", "k", "n", "per_rep", "order_seed", "pair", "pass", "position", "method"}
	ix := names(head, fields...)
	jobs := slices.Clone(roster)
	rng := rand.New(rand.NewPCG(seed, 9601))
	rng.Shuffle(len(jobs), func(i, j int) { jobs[i], jobs[j] = jobs[j], jobs[i] })
	it := strconv.Itoa
	perRep := "4"
	if phase == "setup" {
		perRep = "1"
	}
	for i, j := range jobs {
		id := rng.Uint64()
		gen := rand.New(rand.NewPCG(id, 0x710c))
		want := []string{phase, strconv.FormatUint(seed, 10), it(i), j.name, j.group, j.m, j.k, j.n, perRep, strconv.FormatUint(id, 10)}
		for p := range pairs {
			order := gen.Perm(len(j.methods))
			for d := range 2 {
				for pos, k := range order {
					row, e := in.Read()
					if e != nil {
						return fmt.Errorf("job %d pair %d: %w", i, p, e)
					}
					cell := append(want, it(p), it(d), it(pos), j.methods[k])
					for col, w := range cell {
						f := fields[col]
						if s := row[ix[f]]; s != w {
							return fmt.Errorf("job %d pair %d pass %d position %d field %s: got %q, expected %q", i, p, d, pos, f, s, w)
						}
					}
				}
				slices.Reverse(order)
			}
		}
	}
	if _, e = in.Read(); e != io.EOF {
		return fmt.Errorf("extra or malformed observation: %v", e)
	}
	return nil
}

func open(path string, process func(io.Reader)) {
	f, e := os.Open(path)
	if e != nil {
		panic(e)
	}
	defer f.Close()
	if strings.HasSuffix(path, ".gz") {
		z, e := gzip.NewReader(f)
		if e != nil {
			panic(e)
		}
		defer z.Close()
		process(z)
	} else {
		process(f)
	}
}

func main() {
	seed := flag.Uint64("series", 0, "job-order seed")
	path := flag.String("roster", "", "unshuffled -audit CSV, or sumbench counts with -counts")
	phase := flag.String("phase", "product", "product or setup")
	counts := flag.Bool("counts", false, "read public sumbench counts and expand widths and BLAS")
	flag.Parse()
	if *seed == 0 || *path == "" || flag.NArg() != 1 {
		panic("specify -series, -roster, and the raw observation file")
	}
	var jobs []job
	open(*path, func(r io.Reader) { jobs = load(r, *phase, *counts) })
	open(flag.Arg(0), func(r io.Reader) {
		if err := replay(r, jobs, *phase, *seed, 12); err != nil {
			panic(err)
		}
	})
	fmt.Println("verified", len(jobs), "jobs", *phase, *seed)
}
