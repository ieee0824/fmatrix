package main

import (
	"fmt"
	"slices"

	"fmatrix/internal/flowcases"
	"fmatrix/internal/matrixcases"
)

// All matrices are row-major. The two batches have equal width so a
// single fee per static gate has the same weight in both prices.
type example struct {
	name             string
	m, d, n          int
	a, train, future []int64
}

// Preserve the defining structures, including the exceptional final
// column and complete four-column digit groups. No fitted cuts are used.
func project(c flowcases.Case) (example, error) {
	if c.N != 1 {
		return example{}, fmt.Errorf("expected single-column flow case %q", c.Name)
	}
	const d = 32
	m := d
	switch c.Group {
	case "fork":
		m = d / 2
	case "ready":
	case "opposite":
		m = d - 1
	case "reuse":
		m = d - 2
	case "groups":
		m = 64
	default:
		return example{}, fmt.Errorf("unknown flow family %q", c.Group)
	}
	p := example{c.Name, m, d, 2, make([]int64, m*d), make([]int64, 2*d), make([]int64, 2*d)}
	for j := range d {
		t := j
		switch c.Group {
		case "opposite", "reuse":
			if j == d-1 {
				t = c.K - 1
			}
		case "groups":
			if j >= 16 {
				t += 16
			}
		}
		for i := range m {
			row := i
			if c.Group == "groups" {
				row = (257 * i) % c.M
			}
			p.a[i*d+j] = c.A[row*c.K+t]
		}
		for b := range 2 {
			p.train[2*j+b] = c.B[b][t]
			p.future[2*j+b] = c.B[2+b][t]
		}
	}
	return p, nil
}

func synthetic() ([]example, error) {
	var out []example
	byName := make(map[string]example)
	for _, c := range flowcases.Examples() {
		p, err := project(c)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
		byName[p.name] = p
	}
	for _, pair := range [][2]string{
		{"ready-empty", "ready-arrived"},
		{"reuse-shared", "reuse-distinct"},
		{"groups-all", "groups-eight"},
	} {
		for j := range 2 {
			p, q := byName[pair[j]], byName[pair[1-j]]
			if p.name == "" || p.m != q.m || p.d != q.d || p.n != q.n ||
				!slices.Equal(p.a, q.a) || slices.Equal(p.future, q.future) {
				return nil, fmt.Errorf("invalid transfer pair %v", pair)
			}
			p.name += "-shift"
			p.future = q.future
			out = append(out, p)
		}
	}
	for _, k := range []int{4, 8, 16} {
		out = append(out, shift(k))
	}
	for _, k := range []int{8, 32} {
		out = append(out, sharp(k))
	}
	return append(out, periodic(), stitch(), tail()), nil
}

// Invertible binary A. Train on k active a_i, then switch to k-1
// active u_i plus the final column z. See MERGE_TRAIN_TRANSFER.md.
func shift(k int) example {
	d := 3*k + 1
	p := example{fmt.Sprintf("transfer-%d", k), d, d, 1, make([]int64, d*d), make([]int64, d), make([]int64, d)}
	z := d - 1
	for i := range k {
		first, second, u := 2*i, 2*i+1, 2*k+i
		p.a[i*d+first], p.a[i*d+second], p.a[i*d+z] = 1, 1, 1
		p.a[(2*k+i)*d+second] = 1
		for j := range k {
			p.a[(k+i)*d+2*j+1] = 1
		}
		p.a[(k+i)*d+u], p.a[(k+i)*d+z] = 1, 1
		p.train[first] = 1
		if i < k-1 {
			p.future[u] = 1
		}
	}
	p.a[z*d+z], p.future[z] = 1, 1
	return p
}

// Five-column strict separation in MERGE_TRAIN_PRIOR.md.
func sharp(k int) example {
	m := 3 * k * (k + 1)
	p := example{fmt.Sprintf("sharp-%d", k), m, 5, 1, make([]int64, 0, m*5),
		[]int64{1, 1, 1, 1, 1}, []int64{1, -1, 2, -1, 1}}
	for i := int64(k + 4); i <= int64(2*k+4); i++ {
		for j := int64(3); j <= int64(k+2); j++ {
			for _, v := range [][3]int64{{2, -1, 0}, {2, -2, 1}, {0, 1, -1}} {
				p.a = append(p.a, i, v[0]-i, v[1], j, v[2]-j)
			}
		}
	}
	return p
}

// Three distinct recurring prefixes force an exact correction charge.
func periodic() example {
	const d = 48
	p := example{"period-3", 1, d, 1, make([]int64, d), make([]int64, d), make([]int64, d)}
	for j := range d {
		p.a[j] = 1
		p.train[j] = [3]int64{1, 1, -2}[j%3]
		p.future[j] = 1 - 2*int64(j%2)
	}
	return p
}

// The first pass combines two or more witnesses more cheaply than
// any one of them. The new batch comes from a different generator.
func stitch() example {
	return example{"stitch", 2, 6, 4,
		[]int64{-1, -1, -1, -1, -1, -1, -2, 0, 2, -2, -1, 0},
		[]int64{0, 2, 0, -1, 0, -2, 2, 0, 0, 0, 1, 0, 2, 0, -2, 2, 0, 2, 2, 0, -2, -2, -1, -1},
		matrixcases.Inputs(6, 4, 6123, false)}
}

// A fixed row slice and a fixed window of coordinates. The physical
// order and scale groups of the integer-digit cases are preserved.
func external(set, dir string) ([]example, error) {
	var specs []matrixcases.Spec
	var names []string
	switch set {
	case "public":
		if dir == "" {
			return nil, fmt.Errorf("public needs -dir with .pmm1 files")
		}
		var err error
		specs, err = matrixcases.Public(dir)
		if err != nil {
			return nil, err
		}
		names = []string{"corpus-uci-tic", "corpus-uci-chess", "corpus-mnist-0", "varied-fashion-0", "varied-kmnist-0"}
	case "weights":
		specs = matrixcases.Weights()
		names = []string{"digits-head", "digits-q0", "digits-down0"}
	default:
		return nil, fmt.Errorf("unknown set %q", set)
	}
	var out []example
	for _, name := range names {
		j := slices.IndexFunc(specs, func(s matrixcases.Spec) bool { return s.Name == name })
		if j < 0 {
			return nil, fmt.Errorf("missing case %q", name)
		}
		v, err := specs[j].Load()
		if err != nil {
			return nil, err
		}
		const m, d, n = 64, 32, 8
		if v.K != 128 || v.M < m {
			return nil, fmt.Errorf("unexpected shape for %q", name)
		}
		a := make([]int64, m*d)
		lo := 0
		if set == "public" && v.Family != "uci" {
			lo = 48
		}
		for i := range m {
			copy(a[i*d:][:d], v.A[i*v.K+lo:][:d])
		}
		for _, sparse := range []bool{false, true} {
			label := "-dense"
			if sparse {
				label = "-sparse"
			}
			out = append(out, example{name + label, m, d, n, a,
				matrixcases.Inputs(d, n, 1307, sparse), matrixcases.Inputs(d, n, 2903, sparse)})
		}
	}
	return out, nil
}

// A seven-coordinate example where TrainRuns has a strictly wrong
// minimizer. Each string gives all eight prefixes of one sample.
func tail() example {
	xs := [...]string{"02010210", "01020120", "00100100", "00000012", "01202220", "00001000"}
	p := example{"tail-7", 1, 7, len(xs), []int64{1, 1, 1, 1, 1, 1, 1},
		make([]int64, 7*len(xs)), matrixcases.Inputs(7, len(xs), 7719, false)}
	for h, s := range xs {
		for j := range 7 {
			p.train[j*p.n+h] = int64(s[j+1]) - int64(s[j])
		}
	}
	return p
}
