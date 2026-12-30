// Package matrixcases supplies row-major integer matrices, one at a
// time. The public and weight fixtures stay outside the repository.
package matrixcases

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"

	"fmatrix/internal/fixture"
)

type Matrix struct {
	Name, Family string
	M, K         int
	A            []int64
	// Optional external row grouping used to construct the matrix.
	// Never inferred from test right-hand sides.
	Labels []int
}

type Spec struct {
	Name, Family string
	M, K         int
	load         func() (Matrix, error)
}

func (s Spec) Load() (Matrix, error) { return s.load() }

func fromBytes(name, family string, m, k int, p []int8) Matrix {
	a := make([]int64, len(p))
	for i, v := range p {
		a[i] = int64(v)
	}
	return Matrix{Name: name, Family: family, M: m, K: k, A: a}
}

// Public uses exactly the manifest and binary slices of sumbench.
func Public(dir string) ([]Spec, error) {
	file, err := os.Open("results/row-order/varied/cases.csv")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) != 29 {
		return nil, fmt.Errorf("need all 28 public cases")
	}
	var out []Spec
	for _, line := range rows[1:] {
		if len(line) < 10 {
			return nil, fmt.Errorf("short manifest record")
		}
		m, e := strconv.Atoi(line[1])
		if e != nil || m < 1 || m > 20000 || line[2] != "128" || line[0] != filepath.Base(line[0]) {
			return nil, fmt.Errorf("invalid public matrix %q", line[0])
		}
		name, family, digest := line[0], line[9], line[7]
		out = append(out, Spec{name, family, m, 128, func() (Matrix, error) {
			raw, e := os.ReadFile(filepath.Join(dir, name+".pmm1"))
			if e != nil {
				return Matrix{}, e
			}
			end := 64 + m*128
			if len(raw) < end+512 || fmt.Sprintf("%x", sha256.Sum256(raw[64:end+512])) != digest {
				return Matrix{}, fmt.Errorf("bad input digest %s", name)
			}
			a := make([]int64, m*128)
			for j, x := range raw[64:end] {
				if x > 1 {
					return Matrix{}, fmt.Errorf("nonbinary data %s", name)
				}
				a[j] = int64(x)
			}
			return Matrix{Name: name, Family: family, M: m, K: 128, A: a}, nil
		}})
	}
	return out, nil
}

// Weights returns only the integer digits of the pinned BF16
// matrices. No floating-point scale is included in the product.
func Weights() []Spec {
	var out []Spec
	for _, key := range []string{"head", "q0", "down0", "q11", "down11", "q23", "down23"} {
		name := "digits-" + key
		out = append(out, Spec{name, "weights", 384, 128, func() (Matrix, error) {
			data, e := fixture.WeightSample(key, 128)
			if e != nil {
				return Matrix{}, e
			}
			a, _, e := fixture.Group4(data, 384, 128, 32)
			if e != nil {
				return Matrix{}, e
			}
			return fromBytes(name, "weights", 384, 128, a), nil
		}})
	}
	return out
}

// Inputs splits independent streams by role. A sparse vector has
// about 1/16 of the positions drawn from the nonzero ternary digits.
func Inputs(k, width int, seed uint64, sparse bool) []int64 {
	r := rand.New(rand.NewPCG(seed, uint64(k)*1009+uint64(width)))
	x := make([]int64, k*width)
	for i := range x {
		if !sparse {
			x[i] = int64(int8(r.Uint32()))
			continue
		}
		if r.IntN(16) == 0 {
			x[i] = 1 - 2*int64(r.IntN(2))
		}
	}
	return x
}

func Product(a, x []int64, m, k, width int) []int64 {
	out := make([]int64, m*width)
	for i := range m {
		for j := range width {
			var v uint64
			for t := range k {
				v += uint64(a[i*k+t]) * uint64(x[t*width+j])
			}
			out[i*width+j] = int64(v)
		}
	}
	return out
}
