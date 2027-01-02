//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
)

func main() {
	var input, output bytes.Buffer
	put := func(b *bytes.Buffer, v any) {
		if err := binary.Write(b, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	put(&input, uint32(0))
	put(&output, uint32(0x324d4953))
	count := uint32(0)
	fmt.Println("case,m,k,n,answers,require_nonfinite,require_repair,require_accept,require_shift,require_marker")
	const m, n = 2, 10
	for mode, label := range []string{"center", "support", "mixed", "pair"} {
		for _, k := range []int{1, 1024, 1025, 4097, 16384, 32768} {
			for kind, name := range []string{"random", "aligned", "cancel", "zeros", "lower", "shift"} {
				rng := rand.New(rand.NewPCG(uint64(608300+mode), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				over, redo, accept, shift, marker := 0, 0, 0, 0, 0
				switch kind {
				case 0:
					for i := range a {
						a[i] = int8(rng.IntN(3) - 1)
					}
					for i := range b {
						b[i] = int8(rng.IntN(3) - 1)
					}
					accept = 1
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
					if mode != 3 && k >= 1024 {
						over = 1
						redo = 1
					}
					if mode == 3 && k >= 4097 {
						marker = 1
						redo = 1
					}
				case 3:
					accept = 1
				case 4:
					for i := range a {
						a[i] = 1
					}
					for i := range min(k, 1024) {
						b[n*i] = 1
					}
					if k >= 1024 {
						redo = 1
					}
				case 5:
					// Each nontrivial section contributes about 4.7M
					// and 4.9M. The final unrecentered values exceed
					// the finite range, even though the low digits are zero.
					for i := range k {
						a[i] = 1
						a[k+i] = -1
					}
					steps := (k + 1023) / 1024
					for i := range steps {
						start, end := i*k/steps, (i+1)*k/steps
						for l := start; l < min(start+72, end); l++ {
							b[n*l+6] = 1
						}
					}
					if mode != 3 && k > 1024 {
						shift = 1
						accept = 1
					}
				}
				put(&input, [7]uint32{uint32(mode), uint32(k), uint32(over), uint32(redo), uint32(accept), uint32(shift), uint32(marker)})
				put(&input, a)
				put(&input, b)
				for i := range m {
					for j := range n {
						z := 0
						for l := range k {
							z += int(a[i*k+l]) * int(b[l*n+j])
						}
						put(&output, float32(z))
					}
				}
				fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", label, name, k, m, k, n, m*n, over, redo, accept, shift, marker)
				count++
			}
		}
	}
	if input.Len() > 1<<24 {
		panic("guest input too large")
	}
	binary.LittleEndian.PutUint32(input.Bytes(), count)
	put(&output, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", input.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", output.Bytes(), 0600); err != nil {
		panic(err)
	}
}
