package main

import (
	"bufio"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type matrix struct {
	r, c int
	v    []int64
}

func makeMatrix(r, c int, value func(int, int) int64) matrix {
	x := matrix{r, c, make([]int64, r*c)}
	if value != nil {
		for i := range r {
			for j := range c {
				x.v[i*c+j] = value(i, j)
			}
		}
	}
	return x
}

func (x matrix) at(i, j int) int64 { return x.v[i*x.c+j] }

func (x matrix) transpose() matrix {
	return makeMatrix(x.c, x.r, func(i, j int) int64 { return x.at(j, i) })
}

func literal(n int, a ...int64) matrix { return matrix{len(a) / n, n, a} }

type problem struct {
	name string
	seed uint32
	a, b matrix
}

type source uint32

func (s *source) next() uint32 {
	*s = 1664525*(*s) + 1013904223
	return uint32(*s)
}

func expense(m int) matrix {
	return makeMatrix(m, 128, func(i, j int) int64 {
		x := 127*i/(m-1) - j
		return int64(1 + max(x, -x))
	})
}

// Stratify by position, with no access to the left matrix or its plan.
func strata(w int, seed uint32, jitter bool) matrix {
	var masks [9][]int
	for mask := range 256 {
		n := bits.OnesCount8(uint8(mask))
		masks[n] = append(masks[n], mask)
	}
	s := source(seed)
	b := makeMatrix(128, w, nil)
	for j := range w {
		for g := range 16 {
			n, u := 4, s.next()>>28
			if jitter && u == 0 {
				n--
			} else if jitter && u == 15 {
				n++
			}
			q := uint64(1<<32) / uint64(len(masks[n]))
			k := uint64(s.next()) / q
			for k >= uint64(len(masks[n])) {
				k = uint64(s.next()) / q
			}
			for t := range 8 {
				b.v[(8*g+t)*w+j] = int64(1 + ((masks[n][k] >> t) & 1))
			}
		}
	}
	return b
}

func shuffled(a, b matrix) (matrix, matrix) {
	s := source(791)
	p := make([]int, a.c)
	for i := range p {
		p[i] = i
	}
	for i := len(p) - 1; i > 0; i-- {
		j := int(uint64(i+1) * uint64(s.next()) >> 32)
		p[i], p[j] = p[j], p[i]
	}
	x := makeMatrix(a.r, a.c, func(i, j int) int64 { return a.at(i, p[j]) })
	y := makeMatrix(b.r, b.c, func(i, j int) int64 { return b.at(p[i], j) })
	return x, y
}

// The SGB queen8_8 vertex order is row-major. Derive the graph without
// a network request, and check it against the normalized public file.
func queen() matrix {
	return makeMatrix(64, 64, func(i, j int) int64 {
		x, y := i/8-j/8, i%8-j%8
		if i != j && (x == 0 || y == 0 || x == y || x == -y) {
			return 1
		}
		return 0
	})
}

func examples(sweep bool) []problem {
	u, v := expense(8), expense(128)
	q := queen()
	out := []problem{{"queen8_8", 0, q, q}}
	seeds, widths := 1, []int{256}
	if sweep {
		seeds, widths = 9, []int{128, 256, 512}
	}
	for _, w := range widths {
		for i := range seeds {
			seed := uint32(73 + i)
			out = append(out,
				problem{"fixed", seed, u, strata(w, seed, false)},
				problem{"jitter", seed, u, strata(w, seed, true)})
		}
	}
	a, b := shuffled(u, strata(256, 73, false))
	s := source(19)
	x := makeMatrix(32, 128, func(i, j int) int64 { return 1 + int64(s.next()>>31) })
	rhs := func(w int, f func(uint32) int64) matrix {
		s := source(73)
		return makeMatrix(w, 128, func(i, j int) int64 { return f(s.next()) }).transpose()
	}
	iid := rhs(256, func(t uint32) int64 { return 1 + int64(t>>31) })
	pulse := rhs(256, func(t uint32) int64 {
		if t>>27 == 0 {
			return 2
		}
		return 1
	})
	wide := rhs(64, func(t uint32) int64 { return 2 + int64(t>>12) })
	out = append(out,
		problem{"shuffled", 73, a, b},
		problem{"full-left", 73, v, strata(256, 73, true)},
		problem{"pulse", 73, v, pulse},
		problem{"iid", 73, x, iid},
		problem{"wide", 73, x, wide},
		problem{"gram-wide", 0, u, u.transpose()},
	)
	return append(out, witnesses()...)
}

func witnesses() []problem {
	id := makeMatrix(4, 4, func(i, j int) int64 {
		if i == j {
			return 1
		}
		return 0
	})
	denseGram := makeMatrix(4, 4, func(i, j int) int64 { return int64((i + 1) * (j + 1)) })
	weight := func(t int64) problem {
		return problem{fmt.Sprintf("weight%d", t), 0,
			literal(6, 1, 0, -1, 1, 1, 1, -1, -1, -1, 2, 3, 4),
			literal(2, -1, -6, 0, 2*t, -t, -2*t, 1, 1, 1, 1, 1, 1)}
	}
	return []problem{
		{"one-way", 0, literal(4, 1, 2, 1, 1, 2, 1, 1, 1), literal(2, 3, 6, 3, 6, 2, 4, 2, 4)},
		{"sibling", 0, literal(4, 1, 1, 1, 1, 2, 2, 2, 2), literal(2, 1, 2, -1, -2, 1, 2, 1, 2)},
		{"physical", 0, literal(2, 1, 2, 2, 4), literal(2, 1, 2, 3, 5)},
		{"identity", 0, id, id}, {"dense-gram", 0, denseGram, denseGram},
		weight(4), weight(5),
		{"collision", 0, literal(4, 1, 1, 1, 1, 1, 1, 2, 3), literal(2, 2, 1, 1, 2, 1, 1, 1, 1)},
		{"oriented", 0, literal(4, 1, 1, 1, 1, 1, 2, 3, 4, 2, 3, 4, 5),
			literal(4, 1, 1, 2, 3, 1, 2, 3, 5, 1, 3, 4, 7, 1, 5, 6, 11)},
	}
}

// FNV-1a over row-major bytes, only for comparing the binary graph
// fixtures independently of line endings and the order of their arcs.
func graphID(x matrix) uint64 {
	h := uint64(14695981039346656037)
	for _, v := range x.v {
		h = (h ^ uint64(v)) * 1099511628211
	}
	return h
}

func readGraph(in io.Reader, n, arcs int, expected uint64) (matrix, error) {
	x := makeMatrix(n, n, nil)
	sc := bufio.NewScanner(in)
	count, header := 0, false
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 0 || f[0] == "c" {
			continue
		}
		if !header && len(f) == 4 && f[0] == "p" && f[1] == "edge" &&
			f[2] == strconv.Itoa(n) && f[3] == strconv.Itoa(arcs) {
			header = true
			continue
		}
		if !header || len(f) != 3 || f[0] != "e" {
			return matrix{}, fmt.Errorf("unexpected graph record %q", sc.Text())
		}
		u, e1 := strconv.Atoi(f[1])
		v, e2 := strconv.Atoi(f[2])
		if e1 != nil || e2 != nil || u < 1 || v < 1 || u > n || v > n || u == v || x.at(u-1, v-1) != 0 {
			return matrix{}, fmt.Errorf("invalid or repeated arc %q", sc.Text())
		}
		x.v[(u-1)*n+v-1] = 1
		count++
	}
	if err := sc.Err(); err != nil {
		return matrix{}, err
	}
	if !header || count != arcs || graphID(x) != expected {
		return matrix{}, fmt.Errorf("unexpected graph: %d arcs, ID %016x", count, graphID(x))
	}
	return x, nil
}

func miles(dir string) ([]problem, error) {
	read := func(name string, arcs int, id uint64) (matrix, error) {
		f, err := os.Open(filepath.Join(dir, name+".col"))
		if err != nil {
			return matrix{}, err
		}
		defer f.Close()
		x, err := readGraph(f, 128, arcs, id)
		if err != nil {
			return matrix{}, fmt.Errorf("%s: %w", name, err)
		}
		return x, nil
	}
	u, err := read("miles250", 774, 0x2e851501295de76b)
	if err != nil {
		return nil, err
	}
	v, err := read("miles500", 2340, 0x89bda4303e39155d)
	if err != nil {
		return nil, err
	}
	var active []int
	for j := range u.c {
		for i := range u.r {
			if u.at(i, j) != 0 {
				active = append(active, j)
				break
			}
		}
	}
	x := makeMatrix(u.r, len(active), func(i, k int) int64 { return u.at(i, active[k]) })
	y := makeMatrix(len(active), v.c, func(k, j int) int64 { return v.at(active[k], j) })
	return []problem{
		{"miles-250-500", 0, u, v}, {"miles-active", 0, x, y},
		{"miles-250-sq", 0, u, u}, {"miles-500-sq", 0, v, v},
	}, nil
}
