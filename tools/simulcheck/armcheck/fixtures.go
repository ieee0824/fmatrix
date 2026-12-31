//go:build ignore

// Invoked explicitly with the very same storage.go used for the host
// benchmarks. Never send the reference answers to the guest.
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
	cases := [][3]int{
		{1, 1, 1}, {7, 13, 11}, {15, 129, 17}, {17, 272, 31}, {33, 513, 23},
		{5, 2047, 7}, {4, 2047, 5}, {96, 96, 96}, {128, 128, 128}, {256, 256, 256},
	}
	wr := func(b *bytes.Buffer, v uint32) {
		if err := binary.Write(b, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	wr(&input, uint32(len(cases)))
	wr(&want, 0x324d4953)
	fmt.Println("case,m,k,n,left_bytes,right_bytes,answers,padded_zeros")
	for idx, s := range cases {
		m, k, n := s[0], s[1], s[2]
		r := rand.New(rand.NewPCG(566, uint64(idx+1)))
		draw := func(l int) []int8 {
			a := make([]int8, l)
			for j := range a {
				a[j] = int8(r.IntN(3)) - 1
			}
			return a
		}
		a, b := draw(m*k), draw(k*n)
		name := fmt.Sprintf("random-%d", idx)
		if m == 4 && k == 2047 {
			name = "extreme"
			for j := range a {
				a[j] = 1 - 2*int8(((j/k)^(j/(2*k)))&1)
			}
			for j := range b {
				b[j] = 1 - 2*int8(j%n%2)
			}
		}
		left, right := storeRows(a, m, k).five, storePlain(b)
		h := (m + 1) / 2
		for _, v := range s {
			wr(&input, uint32(v))
		}
		input.Write(left)
		input.Write(right)
		for input.Len()%4 != 0 {
			input.WriteByte(0)
		}
		// A separate integer dot supplies every expected answer.
		for i := range h {
			for j := range n {
				for _, row := range []int{i, i + h} {
					var v int32
					if row < m {
						for t := range k {
							v += int32(a[row*k+t]) * int32(b[t*n+j])
						}
					}
					wr(&want, math.Float32bits(float32(v)))
				}
			}
		}
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d\n", name, m, k, n, len(left), len(right), m*n, (2*h-m)*n)
	}
	wr(&want, 0x444e4521)
	if input.Len() > 1<<20 {
		panic("oversized guest input")
	}
	if err := os.WriteFile("input.bin", input.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", want.Bytes(), 0600); err != nil {
		panic(err)
	}
}
