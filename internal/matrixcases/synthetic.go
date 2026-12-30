package matrixcases

import (
	"fmt"
	"math/rand/v2"
)

// One deterministic stream per condition. Apart from the degree
// of drift, the sign, base shift and permutation choices are kept
// fixed across the four walk variants for each (m,k,g).
func Walk(m, k, g, edits int, tree bool) Matrix {
	return WalkSeries(m, k, g, edits, tree, 0, 101)
}

// WalkSeries changes the independently seeded matrix and the width
// of the offset alphabet. Changing span leaves the hidden tree,
// column order and exceptional positions unchanged.
func WalkSeries(m, k, g, edits int, tree bool, series uint64, span int) Matrix {
	if m < 1 || k < 1 || g < 1 || g > m || span < 1 || edits < 0 || edits > m {
		panic("walk parameters")
	}
	seed := uint64(m)*1000003 + uint64(k)*503 + uint64(g) + series*1000000007
	structure := rand.New(rand.NewPCG(seed, 5101))
	noise := rand.New(rand.NewPCG(seed, 5102))
	shift := rand.New(rand.NewPCG(seed, 5103))
	labels := structure.Perm(m)
	for j := range labels {
		labels[j] %= g
	}
	perm := structure.Perm(k)
	base := make([]int64, m*k)
	for i := range m {
		base[i*k] = int64(noise.IntN(43) - 21)
	}
	for j := 1; j < k; j++ {
		p := j - 1
		if tree {
			p = structure.IntN(j)
		}
		for i := range m {
			base[i*k+j] = base[i*k+p]
		}
		for t := 0; t < edits; t++ {
			i := t
			if edits < m {
				i = noise.IntN(m)
			}
			pos := i*k + j
			base[pos] = (base[pos]+22+int64(noise.IntN(42)))%43 - 21
		}
	}
	a := make([]int64, m*k)
	offsets := make([]int64, g)
	for j := range k {
		sign := int64(1 - 2*shift.IntN(2))
		for c := range offsets {
			offsets[c] = int64(shift.IntN(span) - span/2)
		}
		for i := range m {
			a[i*k+perm[j]] = sign*base[i*k+j] + offsets[labels[i]]
		}
	}
	kind := "walk"
	if tree {
		kind = "branch"
	}
	if g == 1 {
		labels = nil
	}
	return Matrix{
		Name:   fmt.Sprintf("%s-m%d-k%d-g%d-e%d", kind, m, k, g, edits),
		Family: kind, M: m, K: k, A: a, Labels: labels,
	}
}

func synthetic(name, kind string, m, k int, generate func() Matrix) Spec {
	return Spec{name, kind, m, k, func() (Matrix, error) {
		x := generate()
		x.Name = name
		x.Family = kind
		return x, nil
	}}
}

func walkSpec(m, k, g, edits int, tree bool) Spec {
	kind := "walk"
	if tree {
		kind = "branch"
	}
	name := fmt.Sprintf("%s-m%d-k%d-g%d-e%d", kind, m, k, g, edits)
	return synthetic(name, kind, m, k, func() Matrix { return Walk(m, k, g, edits, tree) })
}

// Orbit compares families with and without drift. The grouped
// cases expose their actual labels so an independent scrambling
// of those labels can serve as a matched negative control.
func Orbit() []Spec {
	var out []Spec
	for _, d := range []int{64, 128, 256, 512, 1024} {
		out = append(out, walkSpec(d, d, 1, 1, false), walkSpec(d, d, 4, 3, true))
	}
	for _, d := range []int{128, 512} {
		out = append(out, walkSpec(d, d, 1, d, false), walkSpec(d, d, 4, d, true),
			walkSpec(d, d, 4, 0, true), walkSpec(d, d, 4, d/8, true))
	}
	for _, m := range []int{384, 4096} {
		out = append(out, walkSpec(m, 128, 1, 4, true), walkSpec(m, 128, 4, m/64, false))
	}
	for kind, tag := range []string{"iid", "sparse", "column", "offset", "duplicate", "triangular"} {
		for _, d := range []int{128, 512} {
			name := fmt.Sprintf("%s-%d", tag, d)
			out = append(out, synthetic(name, "control", d, d, func() Matrix {
				gen := rand.New(rand.NewPCG(5104+uint64(kind), uint64(d)))
				a := make([]int64, d*d)
				for i := range d {
					for j := range d {
						var v int64
						switch tag {
						case "iid":
							v = int64(gen.IntN(31) - 15)
						case "sparse":
							if gen.IntN(32) == 0 {
								v = 1
							}
						case "duplicate":
							v = int64((i*7)%37 - 12)
						case "column":
							v = int64(j%31 - 15)
						case "offset":
							v = int64(i%37 + j%31 - 34)
						case "triangular":
							if j <= i {
								v = 1
							}
						}
						a[i*d+j] = v
					}
				}
				return Matrix{M: d, K: d, A: a}
			}))
		}
	}
	return out
}

// Labels returns a balanced partition or the supplied partition
// and an independent shuffle with identical label multiplicities.
func Labels(a Matrix, shuffle bool) []int {
	groups := append([]int(nil), a.Labels...)
	if groups == nil {
		groups = make([]int, a.M)
		for i := range groups {
			groups[i] = 4 * i / a.M
		}
	}
	if shuffle {
		r := rand.New(rand.NewPCG(5149, uint64(a.M)))
		r.Shuffle(len(groups), func(i, j int) { groups[i], groups[j] = groups[j], groups[i] })
	}
	return groups
}
