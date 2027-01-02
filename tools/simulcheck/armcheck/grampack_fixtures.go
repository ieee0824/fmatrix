//go:build ignore

// Generate reference answers directly from the signed input entries.
// This host does not call any of the guest's carry or checksum routines.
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
	for mode, group := range []string{"sidon", "cubic", "eleven", "cubic47"} {
		n := []int{132, 132, 22, 141}[mode]
		for _, k := range []int{1, 768, 896, 1024, 1088, 1152} {
			m := 2
			for kind, name := range []string{"random", "aligned", "cancel", "zeros", "lower", "same", "collision"} {
				if kind == 6 && (mode == 2 || k < 408) {
					continue
				}
				rng := rand.New(rand.NewPCG(uint64(606300+mode), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3) - 1)
				}
				for i := range b {
					b[i] = int8(rng.IntN(3) - 1)
				}
				over, accept, redo := 0, 0, 0
				switch kind {
				case 0:
					if k <= 768 {
						accept = 1
					}
				case 1, 2:
					for i := range a {
						a[i] = 1
						if kind == 2 && i%k >= k/2 {
							a[i] = -1
						}
					}
					for i := range b {
						b[i] = 1
					}
					if k > 1 {
						over, redo = 1, 1
					}
				case 3:
					clear(a)
					accept = 1
				case 4, 5:
					clear(b)
					for i := range a {
						a[i] = 1
					}
					// A single carry in the lowest digit, or many identical
					// low columns that stretch the Gram row bound.
					for l := range k {
						b[l*n] = 1
						if kind == 5 {
							for j := range n / 3 {
								b[l*n+j] = 1
							}
						}
					}
					if k > 1 {
						redo = 1
					}
				case 6:
					// Exact, nonzero output, with all packed observations zero.
					clear(a)
					clear(b)
					pos, neg := []int{1, 2, 3}, []int{0, 18, 19}
					if mode != 0 {
						pos, neg = []int{1, 4, 5, 43}, []int{0, 2, 11, 42}
					}
					for l := range 408 {
						a[l], a[k+l] = 1, -1
						for _, col := range pos {
							b[l*n+col] = 1
							b[n/3+col] = -1
						}
						for _, col := range neg {
							b[l*n+col] = -1
							b[n/3+col] = 1
						}
					}
					redo = 1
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
