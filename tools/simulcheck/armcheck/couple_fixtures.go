//go:build ignore

// Generate exact reference products directly from signed trit inputs.
// The guest has to observe overflow on the forced cases and a failed
// shared check on the two displaced-digit cases.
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
	put := func(dst *bytes.Buffer, x any) {
		if err := binary.Write(dst, binary.LittleEndian, x); err != nil {
			panic(err)
		}
	}
	put(&src, uint32(0))
	put(&ans, uint32(0x324d4953))
	count := uint32(0)
	fmt.Println("case,m,k,n,answers,require_overflow,require_shared")
	for mode, group := range []string{"ladder", "twist", "couple", "cube"} {
		depths := [][]int{{1536, 2048, 2560, 2895}, {2560, 4096, 5376, 8192}, {384, 512, 640, 768, 1024}, {1536, 2895}}[mode]
		for _, k := range depths {
			for kind, name := range []string{"random", "aligned", "cancel", "shared"} {
				if kind == 3 && (mode != 2 || k < 768) {
					continue
				}
				const m = 2
				n := 45
				if mode == 2 {
					n = 39
				} else if mode == 3 {
					n = 49
				}
				rng := rand.New(rand.NewPCG(uint64(600100+mode), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3) - 1)
				}
				for i := range b {
					b[i] = int8(rng.IntN(3) - 1)
				}
				over, shared := 0, 0
				if kind == 1 || kind == 2 {
					over = 1
					for i := range a {
						x := int8(1)
						if mode == 2 {
							if i%k >= 256 {
								x = 0
							} else if kind == 2 && i%k >= 128 {
								x = -1
							}
						} else if kind == 2 && i%k >= k/2 {
							x = -1
						}
						a[i] = x
					}
					for i := range b {
						b[i] = 1
					}
				}
				if kind == 3 {
					shared = 1
					clear(a)
					clear(b)
					size := 157
					if k == 1024 {
						size = 103
					}
					for i := range size {
						a[k+i] = 1
					}
					for i := range b {
						if i%n < n/3 {
							b[i] = 1
						}
					}
				}
				put(&src, [4]uint32{uint32(mode), uint32(k), uint32(n), uint32(kind)})
				put(&src, a)
				put(&src, b)
				for src.Len()%4 != 0 {
					src.WriteByte(0)
				}
				for i := range m {
					for j := range n {
						z := 0
						for l := range k {
							z += int(a[i*k+l]) * int(b[l*n+j])
						}
						put(&ans, float32(z))
					}
				}
				count++
				fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d\n", group, name, k, m, k, n, m*n, over, shared)
			}
		}
	}
	binary.LittleEndian.PutUint32(src.Bytes(), count)
	put(&ans, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", src.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", ans.Bytes(), 0600); err != nil {
		panic(err)
	}
}
