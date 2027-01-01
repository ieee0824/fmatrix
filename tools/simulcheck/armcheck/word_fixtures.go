//go:build ignore

// Run explicitly with -tags armprobe. The guest sees operands only.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"

	"fmatrix/tools/digitwork"
)

func main() {
	var input, want bytes.Buffer
	cases := []struct {
		name    string
		m, k, n int
	}{
		{"tiny", 1, 1, 1}, {"short", 31, 114, 65}, {"boundary", 13, 115, 129}, {"tail", 17, 116, 73},
		{"all", 5, 224, 135}, {"random", 21, 224, 97}, {"random", 7, 1024, 113},
		{"cancel", 4, 1024, 71}, {"one", 4, 224, 193}, {"extreme", 2, 2047, 9}, {"random", 9, 2047, 11},
	}
	write := func(w *bytes.Buffer, x any) {
		if err := binary.Write(w, binary.LittleEndian, x); err != nil {
			panic(err)
		}
	}
	write(&input, uint32(4*len(cases)))
	write(&input, uint32(0))
	write(&want, uint32(0x324d4953))
	fmt.Println("case,m,k,n,method,d,stops,repairs,answers")
	for ix, c := range cases {
		m, k, n := c.m, c.k, c.n
		g := rand.New(rand.NewPCG(576, uint64(ix+1)))
		a, b := make([]int8, m*k), make([]int8, k*n)
		for i := range a {
			a[i] = int8(g.IntN(3)) - 1
		}
		for i := range b {
			b[i] = int8(g.IntN(3)) - 1
		}
		switch c.name {
		case "all", "cancel", "extreme":
			for i := range a {
				a[i] = 1 - 2*int8(i/k%2)
			}
			for i := range b {
				b[i] = 1 - 2*int8(i%n%2)
				if c.name == "cancel" && i/n >= k/2 {
					b[i] *= -1
				}
			}
		case "one":
			clear(a)
			clear(b)
			for i := range k {
				a[(m-1)*k+i] = 1
				b[i*n+n-1] = 1
			}
		}
		d := 8
		if k > 224 {
			d = 9
		}
		left := digitwork.NewLeft(a, m, k)
		guard := digitwork.NewRight(b, k, n, d)
		for _, tc := range []struct {
			name string
			l    *digitwork.Left
			r    *digitwork.Right
		}{
			{"unit", digitwork.SingleLeft(a, m, k), guard},
			{"full", left, digitwork.NewRight(b, k, n, 0)},
			{"guarded", left, guard}, {"staged", left, digitwork.NewStagedRight(b, k, n)},
		} {
			h, code, right := digitwork.ProbeData(tc.l, tc.r)
			write(&input, h)
			write(&input, code)
			for input.Len()%8 != 0 {
				input.WriteByte(0)
			}
			write(&input, right)
			// Compute the full dot products and expected failures from
			// raw inputs, independently of the packed arithmetic.
			t := 64 / int(h.D)
			groups := (n + t - 1) / t
			bad := make([]bool, m*groups)
			for i := range m {
				for j := range n {
					x, stop := 0, 0
					for u := range k {
						x += int(a[i*k+u]) * int(b[u*n+j])
						if h.Flag != 0 && stop < int(h.Stops) && int(h.Check[stop]) == u+1 {
							q := 1 << (h.D - 2)
							if x < -q || x >= q {
								bad[i*groups+j/t] = true
							}
							stop++
						}
					}
					write(&want, math.Float32bits(float32(x)))
				}
			}
			repairs := 0
			for _, v := range bad {
				if v {
					repairs++
				}
			}
			write(&want, uint32(repairs))
			fmt.Printf("%s,%d,%d,%d,%s,%d,%d,%d,%d\n", c.name, m, k, n, tc.name, h.D, h.Stops, repairs, m*n)
		}
	}
	write(&want, uint32(0x444e4521))
	if input.Len() > 1<<24 {
		panic("fixture too large")
	}
	if err := os.WriteFile("input.bin", input.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", want.Bytes(), 0600); err != nil {
		panic(err)
	}
}
