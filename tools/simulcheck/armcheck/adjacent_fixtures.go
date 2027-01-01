//go:build ignore

// The host computes each answer as an integer dot product.
// No packing, root estimation or exception repair is used here.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
)

func main() {
	var src, ans bytes.Buffer
	put := func(dst *bytes.Buffer, v any) {
		if err := binary.Write(dst, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	put(&src, uint32(32))
	put(&ans, uint32(0x324d4953))
	fmt.Println("case,m,k,n,answers,fallback,nonfinite,cancelled")
	for _, k := range []int{512, 768, 1024, 1152} {
		for binary := range 2 {
			v := adjacentChoice(k, binary == 1)
			for kind, name := range []string{"random", "corners", "tails", "dense"} {
				const m, h = 4, 19
				const n = 4 * h
				rng := rand.New(rand.NewPCG(uint64(593100+binary), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3)) - 1
				}
				for i := range b {
					b[i] = int8(rng.IntN(3)) - 1
				}
				if kind > 0 {
					for i := range k {
						for row := range m {
							live := v.xLimit()
							if row >= m/2 {
								live = v.d - 1
							}
							if kind == 3 {
								live = k
							}
							a[row*k+i] = 0
							if i < live {
								a[row*k+i] = int8(1 - 2*(row%2))
							}
						}
						for col := range n {
							// All 8 patterns of finite/missing edges in
							// one case. A prefix followed by its negative
							// tests a return to an in-range final answer.
							s := int8(1 - 2*((col%h)%2))
							if kind == 2 && i >= min(k, v.d-1)/2 {
								s = -s
							}
							panel := col / h
							if panel > 0 && ((col%h)>>(panel-1))&1 == 0 {
								s = 0
							}
							b[i*n+col] = s
						}
					}
				}
				put(&src, [3]uint32{uint32(k), h, uint32(binary)})
				put(&src, a)
				put(&src, b)
				for src.Len()%4 != 0 {
					src.WriteByte(0)
				}
				var weight [m]int
				for row := range m {
					for _, x := range a[row*k:][:k] {
						if x != 0 {
							weight[row]++
						}
					}
					for col := range n {
						s := 0
						for i := range k {
							s += int(a[row*k+i]) * int(b[i*n+col])
						}
						put(&ans, float32(s))
					}
				}
				fallback, bad, cancel := 0, 0, 0
				for row := range m / 2 {
					if weight[row] > v.xLimit() || weight[row+m/2] >= v.d {
						fallback = 1
					}
				}
				if fallback == 0 {
					for row := range m / 2 {
						for col := range 3 * h {
							sum := 0
							lost := false
							for i := range k {
								l := int(a[row*k+i]) + v.a*int(a[(row+m/2)*k+i])
								r := int(b[i*n+col]) + v.b*int(b[i*n+col+h])
								sum += l * r
								lost = lost || max(sum, -sum) >= 1<<24
							}
							if lost {
								bad++
								if max(sum, -sum) < 1<<24 {
									cancel++
								}
							}
						}
					}
				}
				put(&ans, [2]uint32{uint32(fallback), uint32(bad)})
				fmt.Printf("%s-%d-%d,%d,%d,%d,%d,%d,%d,%d\n", name, k, binary, m, k, n, m*n, fallback, bad, cancel)
			}
		}
	}
	put(&ans, uint32(0x444e4521))
	for name, b := range map[string]*bytes.Buffer{"input.bin": &src, "expected.bin": &ans} {
		if err := os.WriteFile(name, b.Bytes(), 0600); err != nil {
			panic(err)
		}
	}
}
