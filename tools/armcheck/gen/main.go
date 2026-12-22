// Build a deterministic, trusted test envelope for the OS-free ARM checker.
// Only the test envelope contains expected output. A real FMR1 file does not.
package main

import (
	"encoding/binary"
	"fmatrix/residual"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
)

type cases struct {
	count uint32
	data  []byte
}

func (v *cases) add(m, k, n, kind int) {
	rng := rand.New(rand.NewPCG(uint64(m*65539+k), uint64(n*31+kind)))
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i, x := range [][]float32{a, b} {
		for j := range x {
			switch kind {
			case 0:
				x[j] = float32(rng.IntN(7) - 3)
			case 1:
				// Ordinary paths with independent stripe resets.
				x[j] = float32(j/3%7 - 3)
			case 2:
				// Nested supports in reverse order plus alternating signs.
				r, t := j/k, j%k
				if i == 1 {
					r, t = j%n, j/n
				}
				if t <= k-1-r%k {
					x[j] = 1 - 2*float32(r%2)
				}
			case 3:
				r, t := j/k, j%k
				if i == 1 {
					r, t = j%n, j/n
				}
				if r >= t {
					x[j] = 3
				} else {
					x[j] = 1
				}
			case 4:
				// Sparse control with direct roots on both sides.
				x[j] = 0
				if rng.IntN(8) == 0 {
					x[j] = float32(rng.IntN(11) - 5)
				}
			}
		}
	}
	var p *residual.Plan
	var err error
	switch kind {
	case 2:
		g := residual.Graph{Signed: true}
		p, _, err = residual.Optimize(a, b, m, k, n, residual.Search{Rows: g, Cols: g, Sweeps: 2})
	case 3:
		var ok bool
		p, ok = residual.TryPaths(a, b, m, k, n, residual.Budget{})
		if !ok {
			panic("missing fast path")
		}
	case 1:
		p, err = residual.Prepare(a, b, m, k, n, residual.Options{RowSpan: 7, ColSpan: 32})
	case 4:
		p, err = residual.Prepare(a, b, m, k, n, residual.Options{RowSpan: 1, ColSpan: 1})
	default:
		p, err = residual.Prepare(a, b, m, k, n, residual.Options{})
	}
	if err != nil {
		panic(err)
	}
	raw, err := p.MarshalBinary()
	if err != nil {
		panic(err)
	}
	q, err := residual.Parse(raw)
	if err != nil {
		panic(err)
	}
	left, right := make([]float32, len(a)), make([]float32, len(b))
	q.Unpack(left, right)
	if !slices.Equal(a, left) || !slices.Equal(b, right) {
		panic("recovery")
	}
	c := make([]float32, m*n)
	q.MulRuns(c, make([]uint64, q.ScratchWords()))
	for j, val := range c {
		var ref int64
		if kind == 3 && m == k && k == n {
			x, y := 1+j/n, 1+j%n
			ref = int64(n + 2*x + 2*y + 4*min(x, y))
		} else {
			for t := range k {
				ref += int64(a[j/n*k+t]) * int64(b[t*n+j%n])
			}
		}
		if val != float32(ref) {
			panic("Go reference mismatch")
		}
	}
	put := func(x uint32) { v.data = binary.LittleEndian.AppendUint32(v.data, x) }
	put(uint32(len(raw)))
	put(uint32(len(c) * 4))
	v.data = append(v.data, raw...)
	for _, x := range c {
		put(math.Float32bits(x))
	}
	v.count++
}

func main() {
	v := cases{data: make([]byte, 12)}
	for _, n := range []int{1, 3, 4, 7, 31, 32, 33, 63, 64, 65, 95, 127, 129, 253, 511} {
		for _, kind := range []int{0, 1, 4} {
			v.add(19, 37, n, kind)
		}
	}
	for _, n := range []int{3, 7, 17, 33} {
		v.add(n, n+1, n, 2)
	}
	for _, d := range []int{64, 257, 512, 1024} {
		v.add(d, d, d, 3)
	}
	if len(v.data) > 32<<20 {
		panic("too many fixtures")
	}
	binary.LittleEndian.PutUint32(v.data, 0x31524d51) // QMR1
	binary.LittleEndian.PutUint32(v.data[4:], uint32(len(v.data)))
	binary.LittleEndian.PutUint32(v.data[8:], v.count)
	if _, err := os.Stdout.Write(v.data); err != nil {
		panic(err)
	}
	fmt.Fprintf(os.Stderr, "%d records / %d bytes\n", v.count, len(v.data))
}
