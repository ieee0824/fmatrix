//go:build ignore

// Oracle for the bare-metal check, run only on the host.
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
	var input, want bytes.Buffer
	put := func(b *bytes.Buffer, v uint32) {
		if err := binary.Write(b, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	limits := [][4]int{{5794, 2, 2895, 2895}, {322, 3, 160, 161}, {310, 3, 154, 174}}
	if len(os.Args) == 2 && os.Args[1] == "levels" {
		limits = nil
		for _, d := range tripleLevels {
			limits = append(limits, [4]int{d.base, 3, d.low, d.high})
		}
	} else if len(os.Args) != 1 {
		panic("unexpected fixture arguments")
	}
	count := 0
	for _, s := range limits {
		count += 1 + (1 << s[1])
	}
	put(&input, uint32(count)|1<<31)
	put(&want, 0x324d4953)
	fmt.Println("case,base,m,k,n,left_bytes,right_bytes,answers")
	for _, s := range limits {
		base, m, lo, hi := s[0], s[1], s[2], s[3]
		g := rand.New(rand.NewPCG(571, uint64(base)))
		for mask := -1; mask < (1 << m); mask++ {
			k, n := hi, 19
			if mask < 0 {
				k = lo
			}
			a, b := make([]int8, m*k), make([]int8, k*n)
			for i := range b {
				b[i] = int8(g.IntN(3) - 1)
			}
			name := "random"
			if mask < 0 {
				for i := range a {
					a[i] = int8(g.IntN(3) - 1)
				}
			} else {
				name = fmt.Sprintf("corner-%d", mask)
				for i := range m {
					w := lo
					if i == m-1 {
						w = hi
					}
					for j := range w {
						a[i*k+j] = 1 - 2*int8((mask>>i)&1)
					}
				}
				for i := range k {
					b[i*n], b[i*n+1] = 1, -1
					for j := 2; j < 8; j++ {
						b[i*n+j] = 1 - 2*int8(j%2)
						if i == j/2-1 {
							b[i*n+j] = 0
						}
					}
				}
			}
			for _, v := range []int{m, k, n, base} {
				put(&input, uint32(v))
			}
			x, y := storePlain(a), storePlain(b)
			input.Write(x)
			input.Write(y)
			for input.Len()%4 != 0 {
				input.WriteByte(0)
			}
			for j := range n {
				for i := range m {
					var val int32
					for t := range k {
						val += int32(a[i*k+t]) * int32(b[t*n+j])
					}
					put(&want, math.Float32bits(float32(val)))
				}
			}
			fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d\n", name, base, m, k, n, len(x), len(y), m*n)
		}
	}
	put(&want, 0x444e4521)
	if input.Len() > 1<<20 {
		panic("wide fixtures too large")
	}
	for name, data := range map[string][]byte{"input.bin": input.Bytes(), "expected.bin": want.Bytes()} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			panic(err)
		}
	}
}
