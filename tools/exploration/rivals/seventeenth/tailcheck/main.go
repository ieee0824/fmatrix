// Command tailcheck independently enumerates actual ordered paths without
// a crossover edge, quotient/remainder screening or a cheapest-suffix DP.
// Input is a list of PMM1 file paths, m, k and a known feasible upper
// bound for prices 3 and 11 (from an existing two-axis encoding + 4).
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

type value struct{ fee, fix uint16 }
type arc struct {
	needed bool
	votes  []value
}
type answer struct{ score, fix, cut int }
type ref struct {
	inside           bool
	m, k, limit      int
	input            []byte
	arcs             [][]arc
	route            [16]*arc
	best             [2]answer
	count, proposals int
}

func (r *ref) init() {
	r.arcs = make([][]arc, r.m)
	for u := 1; u < r.m; u++ {
		r.arcs[u] = make([]arc, (r.m-1)/u+2)
	}
	for i := range r.best {
		r.best[i].score = r.limit + 1
	}
}

// Whole-path header test in a first pass to save vote generation.
// The only exclusions are by the cost of the headers and best cut on
// the complete path. The known upper bound is for both prices.
func (r *ref) walk(u, h, work, q, d int, mark bool) {
	end := (r.m-1)/u + 1
	for b := 2; b <= end; b++ {
		if u == 1 && b == end {
			continue
		}
		x := &r.arcs[u][b]
		r.route[d] = x
		v := u * b
		if v < r.m {
			cut := 8 * (v + (r.m+v-1)/v)
			if cut < work {
				r.walk(v, h+b+2, cut, v, d+1, mark)
			} else {
				r.walk(v, h+b+2, work, q, d+1, mark)
			}
			continue
		}
		total := h + b + 2 + work
		if r.inside {
			total -= work
		}
		if mark {
			r.count++
		}
		if total > r.limit {
			continue
		}
		if mark {
			r.proposals++
			for _, a := range r.route[:d+1] {
				a.needed = true
			}
			continue
		}
		r.evaluate(total, q, d+1)
	}
}

// Group consecutive real rows, then add whole blocks at a stride. Even
// a partially present block gets its actual count and its actual size.
// No predictions, vote arrays or bounds are imported from indexpanel.
func (r *ref) collect() {
	m := r.m
	hist := make([]uint16, m)
	bins := make([]int, m)
	prefix := make([]uint16, m+1)
	for j := range r.k {
		for t := range m {
			prefix[t+1] = prefix[t] + uint16(r.input[t*r.k+j])
		}
		for u := 1; u < m; u++ {
			n := (m + u - 1) / u
			for i := range n {
				hist[i] = prefix[min((i+1)*u, m)] - prefix[i*u]
			}
			for b := 2; b <= n; b++ {
				a := &r.arcs[u][b]
				if !a.needed {
					continue
				}
				if j == 0 {
					a.votes = make([]value, r.k)
				}
				clear(bins[:b])
				pos := 0
				for _, c := range hist[:n] {
					bins[pos] += int(c)
					pos++
					if pos == b {
						pos = 0
					}
				}
				var errors, positive, negative int
				last := (n - 1) % b
				for i, ones := range bins[:b] {
					size := u * (n / b)
					if i < n%b {
						size += u
					}
					if i == last {
						size -= n*u - m
					}
					zeros := size - ones
					if ones < 0 || zeros < 0 {
						panic("bad votes")
					}
					if ones > zeros {
						positive++
						errors += zeros
					} else {
						errors += ones
						if zeros > ones {
							negative++
						}
					}
				}
				a.votes[j] = value{uint16(min(positive, 1+negative)), uint16(errors)}
			}
		}
	}
}

func (r *ref) evaluate(fixed, q, n int) {
	for p, c := range []int{3, 11} {
		if r.inside && p == 1 {
			if n != 2 {
				continue
			}
			c = 3
		}
		current := r.best[p]
		cost, errors := fixed, 0
		for j := 0; j < r.k && cost <= current.score; j++ {
			s, e := 1<<27, 0
			for _, a := range r.route[:n] {
				v := a.votes[j]
				fee := int(v.fee) + int(v.fix)*c
				if fee < s || fee == s && int(v.fix) < e {
					s, e = fee, int(v.fix)
				}
			}
			cost += s
			errors += e
		}
		if cost < current.score || cost == current.score && (errors < current.fix || errors == current.fix && q < current.cut) {
			r.best[p] = answer{cost, errors, q}
		}
	}
}

func main() {
	in := bufio.NewReader(os.Stdin)
	// In --inside mode both results have c=3. The first allows any
	// depth and the second forces two digits, still with width fields.
	inside := len(os.Args) == 2 && os.Args[1] == "--inside"
	for {
		var path string
		var m, k, u3, u11 int
		if _, err := fmt.Fscan(in, &path, &m, &k, &u3, &u11); err == io.EOF {
			return
		} else if err != nil {
			panic(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		if m < 3 || m > 65535 || k < 1 || k > 128 || u3 <= 0 || u11 <= 0 || len(data) < 64+m*k {
			panic("invalid case")
		}
		r := ref{inside: inside, m: m, k: k, input: data[64 : 64+m*k], limit: max(u3, u11)}
		r.init()
		r.walk(1, 4, 1<<28, 0, 0, true)
		r.collect()
		r.walk(1, 4, 1<<28, 0, 0, false)
		if r.best[0].score > u3 || r.best[1].score > u11 {
			panic("missing feasible proposal")
		}
		fmt.Print(r.count, " ", r.proposals)
		for _, v := range r.best {
			fmt.Print(" ", v.score, " ", v.fix, " ", v.cut)
		}
		fmt.Println()
	}
}
