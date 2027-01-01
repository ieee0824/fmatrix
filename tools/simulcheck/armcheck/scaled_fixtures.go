//go:build ignore

// Predict which roots become nonfinite from exact integer prefixes.
// The guest uses ordinary binary32 instructions with a scaled operand.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
)

func main() {
	var src, answers bytes.Buffer
	write := func(d *bytes.Buffer, v any) {
		if err := binary.Write(d, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(&src, uint32(24))
	write(&answers, uint32(0x324d4953))
	fmt.Println("case,m,k,n,checks,answers,fallback,bad_main,bad_check,cancelled_main")
	for _, k := range []int{512, 768, 1024, 1152} {
		for stress := range 2 {
			for kind, name := range []string{"random", "limits", "dense"} {
				v := scaledChoice(k, stress != 0)
				const m, q = 4, 6
				h := v.g * q
				n := 3 * h
				a, b := make([]int8, m*k), make([]int8, k*n)
				rng := rand.New(rand.NewPCG(uint64(591000+stress), uint64(k)))
				if kind == 0 {
					for i := range a {
						a[i] = int8(rng.IntN(3)) - 1
					}
					for i := range b {
						b[i] = int8(rng.IntN(3)) - 1
					}
				} else {
					for i := range k {
						a[i], a[k+i], a[2*k+i] = 1, -1, int8(1-2*(i%2))
					}
					if kind == 1 {
						low, limit := v.limits()
						for i := range k {
							x := b[i*n:][:n]
							x[2*h] = int8(1 - 2*(2*i/k))
							x[2*h+1] = 1
							if i < limit {
								for col := 2; col < h; col += q {
									x[h+col] = 1
								}
							}
							if i <= v.c/2 {
								x[h+3] = -1
							}
							if i < min(low, v.b/2-1) {
								x[4] = 1
							}
						}
					} else {
						for i := range b {
							b[i] = 1
						}
					}
				}
				write(&src, [4]uint32{uint32(k), uint32(h), q, uint32(stress)})
				write(&src, a)
				write(&src, b)
				for src.Len()%4 != 0 {
					src.WriteByte(0)
				}
				var stats [3]uint32
				cancelled := 0
				// Count support directly, independent of the plan's
				// right-only fast acceptance and exception list.
				var truth [m][]int
				xcap, ycap := v.limits()
				for row := range m {
					truth[row] = make([]int, n)
					common := make([]int, n)
					for l := range k {
						for c, y := range b[l*n:][:n] {
							x := int(a[row*k+l] * y)
							truth[row][c] += x
							if x != 0 {
								common[c]++
							}
						}
					}
					for i := range h {
						if common[i] > xcap || common[i+h] > ycap {
							stats[0] = 1
						}
					}
					for _, x := range truth[row] {
						write(&answers, float32(x))
					}
				}
				if stats[0] == 0 {
					for row := range m {
						partial := make([]int, h+q)
						failed := make([]bool, h+q)
						for l := range k {
							y := b[l*n:][:n]
							sign := int(a[row*k+l])
							for i := range h {
								partial[i] += sign * (int(y[i]) + v.b*(int(y[i+h])+v.c*int(y[i+2*h])))
								partial[h+i%q] += sign * v.weights[i/q] * int(y[i+h])
							}
							for i, x := range partial {
								if x >= 1<<24 || x <= -(1<<24) {
									failed[i] = true
								}
							}
						}
						for i, f := range failed {
							if !f {
								continue
							}
							if i >= h {
								stats[2]++
							} else {
								stats[1]++
								if partial[i] == 0 {
									cancelled++
								}
							}
						}
					}
				}
				if kind == 1 && (stats[0] != 0 || stats[1] == 0 || stats[2] == 0 || cancelled < 2) {
					panic(fmt.Sprint(k, stress, stats, cancelled))
				}
				write(&answers, stats)
				fmt.Printf("%s-%d-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", name, k, stress, m, k, n, q, m*n, stats[0], stats[1], stats[2], cancelled)
			}
		}
	}
	write(&answers, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", src.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", answers.Bytes(), 0600); err != nil {
		panic(err)
	}
}
