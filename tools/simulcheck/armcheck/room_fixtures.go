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
	fmt.Println("case,m,k,n,answers,require_overflow,require_shared,require_i64")
	for mode, group := range []string{"joined", "short", "room", "restore"} {
		small := [][3]int{{2, 512, 117}, {2, 640, 147}, {2, 768, 147}, {2, 1024, 117}}
		if mode == 2 {
			small = [][3]int{{3, 1, 5}, {18, 17, 10}, {61, 73, 20}, {192, 256, 45}, {400, 512, 25}}
		}
		if mode == 3 {
			small = [][3]int{{2, 1536, 15}, {2, 2047, 15}, {2, 2048, 15}}
		}
		for _, shape := range small {
			m, k, n := shape[0], shape[1], shape[2]
			for kind, name := range []string{"random", "aligned", "cancel", "shared"} {
				if kind == 3 && mode >= 2 {
					continue
				}
				rng := rand.New(rand.NewPCG(uint64(602200+mode), uint64(k)))
				a, b := make([]int8, m*k), make([]int8, n*k)
				for i := range a {
					a[i] = int8(rng.IntN(3) - 1)
				}
				for i := range b {
					b[i] = int8(rng.IntN(3) - 1)
				}
				over, shared, wide := 0, 0, 0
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
					if mode < 2 {
						over = 1
						// Stay under both support bounds, but force
						// an overflow before any optional cancellation.
						for i := range a {
							if i%k >= 300 {
								a[i] = 0
							} else if kind == 2 && i%k >= 150 {
								a[i] = -1
							}
						}
					} else if mode == 2 && (k >= 512 || k >= 256 && kind == 1) {
						over = 1
						wide = 1
					}
				}

				if kind == 3 {
					shared = 1
					clear(a)
					clear(b)
					size := map[int]int{512: 129, 640: 141, 768: 157, 1024: 103}[k]
					for i := range size {
						a[k+i] = 1
					}
					for i := range b {
						if i%n < n/3 {
							b[i] = 1
						}
					}
				}
				if mode == 3 {
					wide = 1
				}
				put(&src, [8]uint32{uint32(mode), uint32(m), uint32(k), uint32(n), uint32(kind), uint32(over), uint32(shared), uint32(wide)})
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
				fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d\n", group, name, k, m, k, n, m*n, over, shared, wide)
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
