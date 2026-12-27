package main

import (
	"flag"
	"fmt"
	"math/big"
	"math/rand/v2"
)

type word [4]int16
type product struct {
	base  word
	diff  []word
	width int
}

// Only base, diff and encoded rows participate in the scan. The graph
// and the matching are used once to compile the left-hand matrix.
func (g *layout) prepare(b [][4]int8) product {
	p := product{width: g.width(), diff: make([]word, len(g.pair))}
	for _, v := range b[:g.r] {
		for j, x := range v {
			p.base[j] += int16(x)
		}
	}
	for i, e := range g.pair {
		for j := range 4 {
			p.diff[i][j] = int16(b[e.v][j]) - int16(b[e.u][j])
		}
	}
	return p
}

func (p *product) multiply(code []byte) (out [4]int32) {
	acc := p.base
	for off := 1; off < len(code); off += p.width {
		id := int(code[off])
		if p.width == 2 {
			id += int(code[off+1]) << 8
		}
		d := p.diff[id/2]
		if id&1 == 0 {
			for j := range 4 {
				acc[j] += d[j]
			}
		} else {
			for j := range 4 {
				acc[j] -= d[j]
			}
		}
	}
	for j, x := range acc {
		out[j] = int32(x)
	}
	return
}

func direct(b [][4]int8, t []int) (out [4]int32) {
	for _, i := range t {
		for j, v := range b[i] {
			out[j] += int32(v)
		}
	}
	return
}

func trial(g *layout, kind string, trials int, seed uint64) []int {
	count := g.four()
	d, witness := g.witness(kind)
	if g.r <= 18 && g.allCenters() != d {
		panic("maximum differs")
	}
	rng := rand.New(rand.NewPCG(seed, 4883))
	b := make([][4]int8, g.n)
	for i := range b {
		b[i] = [4]int8{-128, 127, int8(rng.Uint32()), int8(255*(i&1) - 128)}
	}
	p := g.prepare(b)
	check := func(t []int) int {
		code := g.route(t)
		g.verify(code, t)
		if p.multiply(code) != direct(b, t) {
			panic("wrong product")
		}
		if int(code[0]) > d {
			panic("above guarantee")
		}
		return int(code[0])
	}
	if check(witness) != d {
		panic("incorrect witness")
	}
	hist := make([]int, d+1)
	sum := 0
	for range trials {
		steps := check(rng.Perm(g.n)[:g.r])
		sum += steps
		hist[steps]++
	}
	comb := new(big.Int).Binomial(int64(g.n), int64(g.r))
	fmt.Printf("%s,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%.6f,%.6f\n", kind, g.r, g.n, comb, len(g.pair), count, d, g.width(), 8+8*len(g.pair), trials, seed, float64(sum)/float64(trials), 1+float64(g.width()*sum)/float64(trials))
	return hist
}

func main() {
	r := flag.Int("root", 12, "number of root columns")
	kind := flag.String("family", "cycle", "star, slow, plus, cycle or dense")
	n := flag.Int("trials", 5000, "uniform test rows")
	all := flag.Bool("examples", false, "run the five demonstration cases")
	seed := flag.Uint64("seed", 77219, "deterministic generator seed")
	flag.Parse()
	if *n < 1 || *n > 1000000 {
		panic("invalid number of trials")
	}
	fmt.Println("family,r,n,possible_rows,differences,checked_sets,worst,step_B,work_B,trials,seed,mean_steps,mean_row_B")
	if *all {
		for _, k := range []string{"star", "slow", "plus", "cycle", "dense"} {
			trial(build(k, *r), k, *n, *seed)
		}
	} else {
		trial(build(*kind, *r), *kind, *n, *seed)
	}
}
