//go:build ignore

// Generate reference answers directly from the signed input entries.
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
	fmt.Println("case,m,k,n,answers,require_overflow,require_accept,require_repair")
	for mode, group := range []string{"waves", "norms", "wider"} {
		small := [][3]int{{2, 4096, 15}, {2, 5376, 15}, {2, 8192, 15}}
		if mode == 0 {
			small = [][3]int{{4, 1, 5}, {12, 5, 5}, {23, 512, 25}, {19, 2047, 10}, {28, 2560, 20}, {17, 3072, 15}}
		}
		for _, shape := range small {
			m, k, n := shape[0], shape[1], shape[2]
			for kind, name := range []string{"random", "aligned", "cancel", "zeros"} {
				rng := rand.New(rand.NewPCG(uint64(604300+mode), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3) - 1)
				}
				for i := range b {
					b[i] = int8(rng.IntN(3) - 1)
				}
				over, accept, redo := 0, 0, 0
				if kind == 1 || kind == 2 {
					for i := range a {
						a[i] = 1
						if kind == 2 && i%k >= k/2 {
							a[i] = -1
						}
					}
					for i := range b {
						b[i] = 1
					}
					if k >= 1024 || k >= 512 && kind == 1 {
						over = 1
						redo = 1
					}
				}
				if kind == 3 {
					clear(a)
					accept = 1
				}
				if kind == 0 && k <= 2560 {
					accept = 1
				}
				put(&src, [8]uint32{uint32(mode), uint32(m), uint32(k), uint32(n), uint32(kind), uint32(over), uint32(accept), uint32(redo)})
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
				fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d\n", group, name, k, m, k, n, m*n, over, accept, redo)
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
