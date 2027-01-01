//go:build ignore

// Build the expected answers from integer inner products. Reconstruct
// the expected decisions from the TRUE carries, without a floating
// point accumulator, packed-table product or production decoder.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
)

func absolute(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func floor(x, b int) int {
	q := x / b
	if x%b < 0 {
		q--
	}
	return q
}

func main() {
	examples := []struct {
		name    string
		b, k, n int
		kind    string
	}{
		{"base25-tail", 25, 383, 9, "random"},
		{"base32-short", 32, 3, 9, "random"},
		{"base129-full", 129, 1024, 9, "random"},
		{"base145-tail", 145, 1152, 9, "random"},
		{"base25-random", 25, 1024, 9, "random"},
		{"base32-random", 32, 1152, 9, "random"},
		{"base25-limit", 25, 1024, 2, "spill"},
		{"base32-cutoff", 32, 1024, 2, "cutoff"},
		{"base32-edge", 32, 1024, 2, "edge"},
		{"base25-signs", 25, 1152, 2, "extreme"},
		{"base32-signs", 32, 1152, 2, "extreme"},
		{"base129-signs", 129, 1024, 2, "extreme"},
		{"base145-signs", 145, 1152, 2, "extreme"},
	}
	var src, answers bytes.Buffer
	write := func(dst *bytes.Buffer, x any) {
		if err := binary.Write(dst, binary.LittleEndian, x); err != nil {
			panic(err)
		}
	}
	write(&src, uint32(len(examples)))
	write(&answers, uint32(0x324d4953))
	fmt.Println("case,base,m,k,n,answers,raw_rejects,fast,inspected,wide,common,dots,changed")
	for idx, ex := range examples {
		b, k, n := ex.b, ex.k, ex.n
		base := b
		if base > 32 {
			base = 10
		}
		a, r := make([]int8, 64*k), make([]int8, k*n)
		rng := rand.New(rand.NewPCG(862307, uint64(idx)))
		if ex.kind == "random" {
			for i := range a {
				a[i] = int8(rng.IntN(3)) - 1
			}
			for i := range r {
				r[i] = int8(rng.IntN(3)) - 1
			}
		} else {
			for i := range r {
				r[i] = int8(1 - 2*(i%2))
			}
			for i := range 64 {
				v := k
				switch ex.kind {
				case "extreme":
					if i%3 == 1 {
						v = -v
					}
				case "spill":
					v = []int{400, -400, 399, -401, 800, -800, 0, 1024}[i%8]
				case "cutoff":
					v = []int{-128, -893, 0, 0}[i/16]
				case "edge":
					v = []int{-128, -892, 0, 0}[i/16]
				}
				for l := 0; l < absolute(v); l++ {
					a[i*k+l] = 1
					if v < 0 {
						a[i*k+l] = -1
					}
				}
			}
		}
		write(&src, [3]uint32{uint32(b), uint32(k), uint32(n)})
		write(&src, a)
		write(&src, r)
		for src.Len()%4 != 0 {
			src.WriteByte(0)
		}
		weight, columns := make([]int, 64), make([]int, n)
		truth, common := make([]int, 64*n), make([]int, 64*n)
		for i, v := range r {
			columns[i%n] += absolute(int(v))
		}
		for row := 0; row < 64; row++ {
			for l := range k {
				x := int(a[row*k+l])
				weight[row] += absolute(x)
				for j := range n {
					z := x * int(r[l*n+j])
					truth[row*n+j] += z
					common[row*n+j] += absolute(z)
				}
			}
		}
		for _, v := range truth {
			write(&answers, float32(v))
		}
		var st [7]uint32
		for first := 0; first < 16; first += 4 {
			peak := 0
			for i := first; i < first+4; i++ {
				peak = max(peak, weight[i], weight[i+16], weight[i+32])
			}
			for j := range n {
				var carry [12]int
				var test uint64
				for g := range 4 {
					i := first + g
					mass := 0
					for l := range k {
						v := 0
						for t := 3; t >= 0; t-- {
							mul := base
							if t == 0 {
								mul = b
							}
							v = int(a[(i+16*t)*k+l]) + mul*v
						}
						mass += absolute(v)
					}
					z := 0
					for t := 3; t >= 0; t-- {
						mul := base
						if t == 0 {
							mul = b
						}
						z = truth[(i+16*t)*n+j] + mul*z
					}
					if mass+absolute(z) > 1<<25 {
						st[0]++
						st[5] += 4
					}
					if b > 32 {
						continue
					}
					c := 0
					for t := range 3 {
						c = floor(truth[(i+16*t)*n+j]+c, b)
						at := 3*g + t
						carry[at] = c
						test += uint64(c+4) << (5 * at)
					}
				}
				if b > 32 {
					continue
				}
				if b == 32 && peak <= 892 && test&(24*((1<<60-1)/31)) == 0 {
					st[1]++
					continue
				}
				st[2]++
				for loc, c := range carry {
					i := first + loc/3 + (loc%3)*16
					v := truth[i*n+j]
					tentative := v + b*(((c+16)&31)-16-c)
					limit := b*32 - absolute(tentative)
					if weight[i] >= limit {
						st[3]++
						if columns[j] >= limit {
							st[4]++
							if common[i*n+j] >= limit {
								st[5]++
								if tentative != v {
									st[6]++
								}
							}
						}
					}
				}
			}
		}
		write(&answers, st)
		fmt.Printf("%s,%d,64,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", ex.name, b, k, n, 64*n, st[0], st[1], st[2], st[3], st[4], st[5], st[6])
	}
	write(&answers, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", src.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", answers.Bytes(), 0600); err != nil {
		panic(err)
	}
}
