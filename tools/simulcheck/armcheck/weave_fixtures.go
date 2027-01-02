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
	var in, out bytes.Buffer
	put := func(b *bytes.Buffer, x any) {
		if err := binary.Write(b, binary.LittleEndian, x); err != nil {
			panic(err)
		}
	}
	put(&in, uint32(0))
	put(&out, uint32(0x324d4953))
	count := uint32(0)
	const m, n = 2, 240
	fmt.Println("case,m,k,n,answers,blind,require_primary_failure,require_check_failure,require_lane_retry,require_accepted_lane")
	for _, k := range []int{1, 800, 857, 858, 896, 1024, 1112, 1152} {
		for kind, label := range []string{"random", "dense", "cancel", "low", "check", "clash"} {
			if k == 1 && kind > 1 || kind == 5 && k != 1152 {
				continue
			}
			a, b := make([]int8, m*k), make([]int8, k*n)
			for l := range k {
				a[l], a[k+l] = 1, -1
			}
			blind, main, check, redo, ok := 0, 0, 0, 0, 0
			if k > 857 {
				blind = 1
			}
			switch kind {
			case 0:
				rng := rand.New(rand.NewPCG(609007, uint64(k)))
				for i := range a {
					a[i] = int8(rng.IntN(3) - 1)
				}
				for i := range b {
					b[i] = int8(rng.IntN(3) - 1)
				}
				ok = 1
			case 1:
				for i := range b {
					b[i] = 1
				}
				if k > 1 {
					main, check, redo = 1, 1, 1
				} else {
					ok = 1
				}
			case 2:
				for i := k / 2; i < k; i++ {
					a[i], a[k+i] = -1, 1
				}
				for i := range b {
					if i%n >= 160 {
						b[i] = 1
					}
				}
				main = 1
			case 3:
				for l := range 400 {
					b[l*n] = 1
				}
				redo, ok = 1, 1
			case 4:
				for l := range k {
					for j := 80; j < 160; j++ {
						b[l*n+j] = 1
					}
				}
				check, redo = 1, 1
			case 5:
				lo, hi := [8]int{0, -1, -2, 1, 2}, [8]int{2, 0, 1}
				for i := range 8 {
					for digit, x := range [3]int{462 * lo[i], 462*hi[i] - lo[i], -hi[i]} {
						for l := range max(x, -x) {
							b[l*n+digit*80+i*10] = 1
							if x < 0 {
								b[l*n+digit*80+i*10] = -1
							}
						}
					}
				}
				redo, ok = 1, 1
			}
			put(&in, [6]uint32{uint32(k), uint32(blind), uint32(main), uint32(check), uint32(redo), uint32(ok)})
			put(&in, a)
			put(&in, b)
			for in.Len()%4 != 0 {
				in.WriteByte(0)
			}
			var want [m * n]float32
			for i := range m {
				for j := range n {
					sum := 0
					for l := range k {
						sum += int(a[i*k+l]) * int(b[l*n+j])
					}
					want[n*i+j] = float32(sum)
				}
			}
			for _, name := range []string{"weave", "padded", "flat", "flat8", "planes"} {
				put(&out, want)
				fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", name, label, k, m, k, n, m*n, blind, main, check, redo, ok)
			}
			count++
		}
	}
	if in.Len() > 1<<24 {
		panic("guest input too large")
	}
	binary.LittleEndian.PutUint32(in.Bytes(), count)
	put(&out, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", in.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", out.Bytes(), 0600); err != nil {
		panic(err)
	}
}
