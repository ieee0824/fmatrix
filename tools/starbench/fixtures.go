// Command starbench measures exact products on structured examples
// and controls with identical dimensions but disrupted structure.
package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/sumcases"
	"fmt"
	"math"
	"math/rand/v2"
)

type spec struct {
	group  string
	b, arg int
}

func (s spec) name() string {
	if s.group == "joined" {
		return fmt.Sprintf("joined-%d-%02d", s.arg, s.b)
	}
	return fmt.Sprintf("%s-%02d", s.group, s.b)
}
func roster() []spec {
	var r []spec
	for _, b := range []int{4, 8, 16, 24, 32, 48} {
		r = append(r, spec{"cross", b, 0})
	}
	for _, g := range []string{"noise", "shuffled", "row", "column", "kron", "separable"} {
		r = append(r, spec{g, 32, 0})
	}
	for _, x := range []spec{{"joined", 16, 3}, {"joined", 8, 4}, {"joined", 8, 5}} {
		r = append(r, x)
	}
	return r
}
func (s spec) dim() int {
	if s.group != "joined" {
		return s.b * s.b
	}
	return s.b * map[int]int{3: 25, 4: 137, 5: 147}[s.arg]
}

type fixture struct {
	spec
	m       int
	data    []int64
	exact64 bool // every intermediate of classical dense products fits binary64 exactly
}

func (s spec) make() fixture {
	b, m := s.b, s.dim()
	rng := rand.New(rand.NewPCG(20261229, uint64(9700+b)))
	var a []int64
	switch s.group {
	case "cross":
		a = sumcases.Cross(b)
	case "joined":
		var size int
		a, size = sumcases.JoinedLayers(s.arg, b)
		if size != m {
			panic("fixture size")
		}
	case "shuffled":
		x := sumcases.Cross(b)
		rows, cols := rng.Perm(m), rng.Perm(m)
		a = make([]int64, len(x))
		for i, u := range rows {
			for j, v := range cols {
				a[i*m+j] = x[u*m+v]
			}
		}
	case "noise":
		a = make([]int64, m*m)
		for j := range a {
			a[j] = rng.Int64N(1<<36) + 2
		}
	case "row", "column", "kron", "separable":
		pattern := make([]int64, b*m)
		for j := range pattern {
			pattern[j] = 2 + int64(rng.IntN(8191))
			if j%m == 0 {
				pattern[j] = 1
			}
		}
		a = make([]int64, m*m)
		for i := range b {
			for j := range b {
				t := 0
				if s.group == "row" {
					t = i
				}
				if s.group == "column" {
					t = j
				}
				c := int64(2 * (i*b + j + 1))
				if i == j {
					c++
				}
				if s.group == "separable" {
					c = int64((i + 1) * (j + 1))
				}
				for p := range b {
					for q := range b {
						a[(i*b+p)*m+j*b+q] = c * pattern[t*m+p*b+q]
					}
				}
			}
		}
	default:
		panic(s.group)
	}
	var mx int64
	for _, v := range a {
		if v < 0 {
			panic("fixture sign")
		}
		mx = max(mx, v)
	}
	if mx > math.MaxInt64/15/int64(m) {
		panic("signed product bound")
	}
	return fixture{s, m, a, mx <= int64(1<<53)/15/int64(m)}
}
func (f fixture) right(n int) []int64 {
	// Independent changes with a common seed across equal dimensions.
	rng := rand.New(rand.NewPCG(9702, uint64(f.m*100+n)))
	x := make([]int64, benchpair.Changes*f.m*n)
	for i := range x {
		x[i] = rng.Int64N(31) - 15
	}
	if f.group == "permuted" {
		_, cols := f.rankPerm()
		tmp := make([]int64, f.m*n)
		for j := range benchpair.Changes {
			view := x[j*f.m*n:][:f.m*n]
			copy(tmp, view)
			for i, v := range cols {
				copy(view[i*n:][:n], tmp[v*n:][:n])
			}
		}
	}
	return x
}
