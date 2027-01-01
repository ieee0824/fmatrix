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
	fmt.Println("case,m,k,n,answers,digits,duet")
	for _, width := range []int{5, 8} {
		levels := []int{384, 511, 512, 640}
		if width == 8 {
			levels = []int{1, 160, 330, 331}
		}
		for _, k := range levels {
			for kind, name := range []string{"random", "corners", "tails", "dense"} {
				const m, h = 4, 37
				n := width * h
				rng := rand.New(rand.NewPCG(uint64(597100+width), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3)) - 1
				}
				for i := range b {
					b[i] = int8(rng.IntN(3)) - 1
				}
				if kind > 0 {
					for row := range m {
						for i := range k {
							x := int8(1 - 2*(row%2))
							if kind == 1 && i >= 511-row/2 {
								x = 0
							}
							if kind == 2 && i >= k/2 {
								x = -x
							}
							a[row*k+i] = x
						}
					}
					for i := range b {
						bit := uint(i % n / h)
						code := (i%h)*83 + kind*7
						b[i] = int8(1 - 2*((code>>bit)&1))
					}
				}
				put(&src, [3]uint32{uint32(k), h, uint32(width)})
				put(&src, a)
				put(&src, b)
				for src.Len()%4 != 0 {
					src.WriteByte(0)
				}
				alt := 0
				for row := range m {
					weight := 0
					for _, x := range a[row*k:][:k] {
						if x != 0 {
							weight++
						}
					}
					if weight > 511 {
						alt = 1
					}
					for col := range n {
						z := 0
						for i := range k {
							z += int(a[row*k+i]) * int(b[i*n+col])
						}
						put(&ans, float32(z))
					}
				}
				put(&ans, uint32(alt))
				fmt.Printf("%s-%d-%d,%d,%d,%d,%d,%d,%d\n", name, width, k, m, k, n, m*n, width, alt)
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
