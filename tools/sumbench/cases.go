// Command sumbench checks and times general exact-integer compressed
// products. All input, construction and output checks precede timing.
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
)

type sample struct {
	name, group string
	a           []int8
	m, k        int
	binary      bool
}

func die(err error) {
	if err != nil {
		panic(err)
	}
}
func check(ok bool, what string) {
	if !ok {
		panic(what)
	}
}

func generated() []sample {
	var all []sample
	add := func(name, group string, m, k int, binary bool, f func(int, int) int8) {
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = f(i, j)
			}
		}
		all = append(all, sample{name, group, a, m, k, binary})
	}
	for _, q := range []int{8, 16, 32, 64} {
		for _, order := range []string{"interleaved", "grouped"} {
			add(fmt.Sprintf("grid-%s-%02d", order, q), "grid", q*q, 2*q, false, func(i, j int) int8 {
				axis, shift := j%2, j/2
				if order == "grouped" {
					axis, shift = j/q, j%q
				}
				x := i / q
				if axis == 1 {
					x = i % q
				}
				return 1 + int8((x+shift)%q)
			})
		}
	}
	for _, n := range []int{64, 256, 512} {
		add(fmt.Sprintf("omit-%03d", n), "omission", n, n, true, func(i, j int) int8 {
			if i == j {
				return 0
			}
			return 1
		})
	}
	add("diagonal-256", "omission", 256, 256, false, func(i, j int) int8 {
		if i == j {
			return 2
		}
		return 1
	})
	// A shared pair plus one private incidence per row. Offsets are
	// strictly shorter than a half turn; no reversed offset can repeat
	// a cross pair. Inputs and outputs are both randomly permuted.
	for _, d := range []int{32, 128, 256} {
		const h = 12
		gen := rand.New(rand.NewPCG(842, uint64(d)))
		rows, cols := gen.Perm(d*h), gen.Perm(2*d)
		add(fmt.Sprintf("rectangles-%03d", d), "rectangles", d*h, 2*d, true, func(i, j int) int8 {
			r, col := rows[i], cols[j]
			g, t := r/h, 1+r%h
			if col/2 == g || col == 2*((g+t)%d)+t%2 {
				return 1
			}
			return 0
		})
	}
	rng := rand.New(rand.NewPCG(20261229, 840))
	add("duplicates", "control", 2048, 128, true, func(i, j int) int8 {
		x := uint64(i%16+1) * 0x9e3779b97f4a7c15
		x ^= uint64(j/64+1) * 0x517cc1b727220a95
		return int8(x >> (j % 64) & 1)
	})
	add("binary-half", "control", 2048, 128, true, func(i, j int) int8 { return int8(rng.IntN(2)) })
	add("binary-sparse", "control", 2048, 128, true, func(i, j int) int8 {
		if rng.IntN(32) == 0 {
			return 1
		}
		return 0
	})
	add("signed-ternary", "control", 2048, 128, false, func(i, j int) int8 {
		if rng.IntN(8) != 0 {
			return 0
		}
		return int8(2*rng.IntN(2) - 1)
	})
	add("signed-uniform", "control", 2048, 128, false, func(i, j int) int8 { return int8(rng.Uint32()) })
	return all
}

func public(dir string) []sample {
	f, err := os.Open("results/row-order/varied/cases.csv")
	die(err)
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	die(err)
	check(len(records) == 29, "expected 28 public inputs")
	var all []sample
	for _, v := range records[1:] {
		m, err := strconv.Atoi(v[1])
		die(err)
		k, err := strconv.Atoi(v[2])
		die(err)
		check(k == 128 && m > 0 && m <= 20000 && v[0] == filepath.Base(v[0]), "input spec")
		buf, err := os.ReadFile(filepath.Join(dir, v[0]+".pmm1"))
		die(err)
		end := 64 + m*k
		check(len(buf) >= end+512 && fmt.Sprintf("%x", sha256.Sum256(buf[64:end+512])) == v[7], "input digest "+v[0])
		a := make([]int8, m*k)
		for i, x := range buf[64:end] {
			check(x <= 1, "binary")
			a[i] = int8(x)
		}
		all = append(all, sample{v[0], v[9], a, m, k, true})
	}
	return all
}

const changes = 4

func rhs(k, n int) []int64 {
	b := make([]int64, k*n*changes)
	rng := rand.New(rand.NewPCG(20261229, uint64(k*1000+n)))
	for j := range b {
		b[j] = int64(int8(rng.Uint32()))
	}
	return b
}
