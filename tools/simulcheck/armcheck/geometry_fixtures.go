//go:build ignore

// The reference output is a direct integer matrix product. For the
// branch counts only, evaluate the common decoder on exact integer sums.
// This verifies that the guest made the same decisions after VFP dots.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
)

func main() {
	cases := []struct {
		name    string
		c, k, n int
		pattern []int
	}{
		{"square-short", 1, 127, 17, nil}, {"diamond-short", 2, 127, 17, nil}, {"octet-short", 4, 127, 17, nil},
		{"square-random", 1, 1024, 17, nil}, {"diamond-random", 2, 1024, 17, nil}, {"octet-random", 4, 1024, 17, nil},
		{"at-bound", 1, 1024, 1, nil}, {"one-past", 1, 1024, 1, nil},
		{"square-deficit", 1, 256, 1, []int{98, 0, 0}},
		{"diamond-tie", 2, 256, 1, []int{82, 0, 0, -115, -1, 0}},
		{"diamond-deficit", 2, 256, 1, []int{0, 0, 116, 0, 0, 0}},
		{"octet-second", 4, 256, 1, []int{70}},
		{"octet-tie", 4, 256, 1, []int{-69, -69, -69, 0, 1, 0, 0, 68}},
		{"octet-deficit", 4, 512, 1, []int{0, 0, 0, 0, 275}},
		{"octet-range", 4, 640, 1, []int{0, 0, 0, 0, 0, 0, 0, 0, 580}},
	}
	var input, expected bytes.Buffer
	write := func(buf *bytes.Buffer, v any) {
		if err := binary.Write(buf, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(&input, uint32(len(cases)))
	write(&expected, uint32(0x324d4953))
	fmt.Println("case,channels,m,k,n,answers,unsafe,ties,second_or_slow,full,deficit,restart")
	for trial, ex := range cases {
		c, k, n := ex.c, ex.k, ex.n
		m := 3 * c
		a, b := make([]int8, m*k), make([]int8, k*n)
		if n > 1 {
			rng := rand.New(rand.NewPCG(654004, uint64(trial)))
			for i := range a {
				a[i] = int8(rng.IntN(3)) - 1
			}
			for i := range b {
				b[i] = int8(rng.IntN(3)) - 1
			}
		} else {
			for i := range b {
				b[i] = 1
			}
			if ex.pattern != nil {
				for i, val := range ex.pattern {
					for j := range oddAbs(val) {
						a[i*k+j] = 1
						if val < 0 {
							a[i*k+j] = -1
						}
					}
				}
			} else {
				at := 0
				put := func(count int, x, y, z int8) {
					for range count {
						a[at], a[k+at], a[2*k+at] = x, y, z
						at++
					}
				}
				put(441, 0, 0, 1)
				put(42, 0, 1, 0)
				put(1, 1, 0, 0)
				if ex.name == "one-past" {
					put(1, 1, 0, 0)
				}
				put(440, 0, 0, -1)
				put(1, 1, 0, -1)
				put(42, 0, -1, 0)
			}
		}
		special := ex.name == "at-bound" || ex.name == "one-past"
		flag := 0
		if special {
			flag = 1
		}
		write(&input, [4]uint32{uint32(c), uint32(k), uint32(n), uint32(flag)})
		write(&input, a)
		write(&input, b)
		for input.Len()%4 != 0 {
			input.WriteByte(0)
		}
		var mass geoQuad
		for l := range k {
			var x, y, h geoQuad
			for i := range c {
				x[i] = int(a[i*k+l])
				y[i] = int(a[(i+c)*k+l])
				h[i] = int(a[(i+2*c)*k+l])
			}
			terms := geoPack(c, x, y, h)
			for i := range c {
				mass[i] += oddAbs(terms[i])
			}
		}
		var stat [6]uint32
		for j := range n {
			var truth geoAnswer
			for i := range m {
				for l := range k {
					truth[i] += int(a[i*k+l]) * int(b[l*n+j])
				}
			}
			for i := range m {
				write(&expected, math.Float32bits(float32(truth[i])))
			}
			var x, y, h geoQuad
			for i := range c {
				x[i], y[i], h[i] = truth[i], truth[i+c], truth[i+2*c]
			}
			z := geoPack(c, x, y, h)
			bad := false
			for i := range c {
				if oddAbs(z[i]) > min(1<<25-mass[i], 1<<24-512) {
					bad = true
				}
			}
			if special {
				want := 2
				if ex.name == "one-past" {
					want++
				}
				if bad != (ex.name == "one-past") || z[0] != want {
					panic("bad boundary")
				}
				write(&expected, uint32(2))
			}
			if bad {
				stat[0]++
				continue
			}
			var v geoAnswer
			var tie bool
			switch c {
			case 1:
				v = squareNearest(z[0])
			case 2:
				var slow bool
				v, slow, tie = diamondNearest(z[0], z[1])
				if slow {
					stat[2]++
				}
			case 4:
				var passes int
				v, passes, tie = octetNearest(z)
				if passes > 1 {
					stat[2]++
				}
				if passes > 2 {
					stat[3]++
				}
			}
			if tie {
				stat[1]++
				continue
			}
			delta := truth.energy(c) - v.energy(c)
			if delta < 0 || delta == 0 && v != truth {
				panic("incorrect minimum")
			}
			stat[4] += uint32(delta)
		}
		if stat[4] > 0 {
			stat[5]++
		}
		write(&expected, stat)
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", ex.name, c, m, k, n, m*n, stat[0], stat[1], stat[2], stat[3], stat[4], stat[5])
	}
	if err := os.WriteFile("input.bin", input.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", expected.Bytes(), 0600); err != nil {
		panic(err)
	}
}
