//go:build ignore

// Independent integer products. The guest receives only raw ternary inputs.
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
	const m = 384
	cases := []struct {
		name string
		k, n int
	}{
		{"unit", 1, 3}, {"tiny", 127, 5}, {"random", 512, 7}, {"random", 1024, 13},
		{"dense", 1024, 3}, {"center", 1024, 2}, {"outerfirst", 1024, 2}, {"outerlast", 1024, 2},
		{"innerA", 1024, 2}, {"innerB", 1024, 2}, {"randomsums", 1024, 3},
	}
	var input, expected bytes.Buffer
	write := func(buf *bytes.Buffer, v any) {
		if err := binary.Write(buf, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(&input, uint32(len(cases)))
	write(&expected, uint32(0x324d4953))
	fmt.Println("case,m,k,n,answers,inner_changed,outer_changed")
	for trial, c := range cases {
		k, n := c.k, c.n
		a, b := make([]int8, m*k), make([]int8, k*n)
		rng := rand.New(rand.NewPCG(188771, uint64(trial)))
		set := func(i, v int) {
			for l := range max(v, -v) {
				a[i*k+l] = 1
				if v < 0 {
					a[i*k+l] = -1
				}
			}
		}
		triple := func(i, x, y, z int) { set(i, x); set(128+i, y); set(256+i, z) }
		switch c.name {
		case "dense":
			for i := range m {
				set(i, k)
			}
		case "center":
			triple(0, -889, 7, 0)
			triple(1, 544, 1024, -719)
			triple(2, -127, 1, 0)
		case "innerA":
			triple(2, 635, 122, -1)
		case "innerB":
			triple(2, -508, 4, 0)
		case "outerfirst":
			triple(102, 1024, -1024, 0)
		case "outerlast":
			triple(127, -1024, -1024, 1024)
		case "randomsums":
			for i := range m {
				set(i, rng.IntN(2*k+1)-k)
			}
		default:
			for i := range a {
				a[i] = int8(rng.IntN(3)) - 1
			}
		}
		for i := range b {
			switch i % n {
			case 0:
				b[i] = 1
			case 1:
				b[i] = -1
			default:
				b[i] = int8(rng.IntN(3)) - 1
			}
		}
		write(&input, [2]uint32{uint32(k), uint32(n)})
		write(&input, a)
		write(&input, b)
		for input.Len()%4 != 0 {
			input.WriteByte(0)
		}
		answer := make([]int, m*n)
		for i := range m {
			for j := range n {
				total := 0
				for l := range k {
					total += int(a[i*k+l]) * int(b[l*n+j])
				}
				answer[i*n+j] = total
				write(&expected, math.Float32bits(float32(total)))
			}
		}
		inner, outer := 0, 0
		for i := range 128 {
			limit := 63
			if i < 102 && i%3 == 1 {
				limit = 60
			}
			for j := range n {
				x, y := answer[i*n+j], answer[(i+128)*n+j]
				if max(x, -x, y, -y) > limit {
					if i < 102 {
						inner++
					} else {
						outer++
					}
				}
			}
		}
		write(&expected, uint32(inner+outer))
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d\n", c.name, m, k, n, m*n, inner, outer)
	}
	write(&expected, uint32(0x444e4521))
	for file, buf := range map[string]*bytes.Buffer{"input.bin": &input, "expected.bin": &expected} {
		if err := os.WriteFile(file, buf.Bytes(), 0600); err != nil {
			panic(err)
		}
	}
}
