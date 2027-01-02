//go:build ignore

// The reference encoder computes the entire 111-bit integer with
// math/big. Answers are direct signed dots on the unmodified inputs.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"
	"math/rand/v2"
	"os"

	"fmatrix/internal/depthplan"
	"fmatrix/internal/tritmeta"
)

func main() {
	var in, out bytes.Buffer
	put := func(b *bytes.Buffer, v any) {
		if err := binary.Write(b, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	put(&in, uint32(0))
	put(&out, uint32(0x324d4953))
	count := uint32(0)
	fmt.Println("case,m,k,n,answers,safe,require_overflow,require_accept,require_repair,bands,calls,prefix_bytes,max_column")
	for _, z := range [][4]int{{10, 7, 10, 36}, {11, 512, 15, 36}, {12, 1024, 10, 36}, {13, 1536, 15, 36}, {14, 2048, 10, 42}, {27, 3072, 20, 48}} {
		m, k, n, g := z[0], z[1], z[2], z[3]
		t := 2*(m/5) + m%5
		sh := depthplan.Shape{Rows: t, Cols: n, Inner: k, Words: int64(m * n)}
		plan := sh.FewestBands(depthplan.Calls(sh.Shortest()))
		if len(plan) == 0 {
			panic("no cuts")
		}
		for kind, name := range []string{"random", "aligned", "cancel", "zeros", "edge", "over"} {
			rng := rand.New(rand.NewPCG(611020, uint64(k)))
			a, b := make([]int8, m*k), make([]int8, k*n)
			for i := range a {
				a[i] = int8(rng.IntN(3) - 1)
			}
			for i := range b {
				b[i] = int8(rng.IntN(3) - 1)
			}
			limit := min(k, g*g-129)
			if kind == 5 && limit == k {
				continue
			}
			overflow, accept, redo := 0, 0, 0
			switch kind {
			case 0:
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
				if k >= 1024 || k == 512 && kind == 1 {
					overflow, redo = 1, 1
				}
			case 3:
				clear(b)
				accept = 1
			case 4, 5:
				clear(b)
				for i := 0; i < limit+kind-4; i++ {
					b[i*n+1] = 1
				}
				accept = 1
			}
			maxCol := 0
			for i := range n {
				w := 0
				for j := range k {
					if b[j*n+i] != 0 {
						w++
					}
				}
				maxCol = max(maxCol, w)
			}
			safe := 0
			if maxCol <= limit {
				safe = 1
			}
			codes := make([]byte, k*n/5)
			for i := range codes {
				for j := 4; j >= 0; j-- {
					codes[i] = codes[i]*3 + byte(1+b[5*i+j])
				}
			}
			original := codes
			for mode, label := range []string{"bit", "tree", "column"} {
				prefix := 14
				codes := append([]byte(nil), original...)
				switch mode {
				case 0:
					rank := new(big.Int)
					for _, x := range codes[:14] {
						rank.Mul(rank, big.NewInt(243))
						rank.Add(rank, big.NewInt(int64(x)))
					}
					rank.SetBit(rank, 111, uint(safe))
					for j := range 14 {
						codes[j] = byte(rank.Uint64())
						rank.Rsh(rank, 8)
					}
				case 1:
					v := tritmeta.New(k + 1)
					prefix = v.Bytes()
					if prefix > len(codes) {
						continue
					}
					v.Pack(codes, codes, maxCol)
				case 2:
					if k < 512 {
						continue
					}
					v := tritmeta.NewMaximum(k)
					prefix = v.Bytes()
					d := 5 * prefix
					if (k-d)*n < d {
						continue
					}
					// Swap raw trits, independently of the byte patch loop.
					y := append([]int8(nil), b...)
					for i := range d {
						u := (k - d + i) * n
						y[u], y[i] = y[i], y[u]
					}
					for i := range codes {
						codes[i] = 0
						for j := 4; j >= 0; j-- {
							codes[i] = codes[i]*3 + byte(1+y[5*i+j])
						}
					}
					v.Pack(codes, codes, maxCol)
				}
				put(&in, [11]uint32{uint32(m), uint32(k), uint32(n), uint32(safe), uint32(overflow), uint32(accept), uint32(redo), uint32(len(plan)), uint32(mode), uint32(prefix), uint32(maxCol)})
				for _, v := range plan {
					put(&in, [2]uint32{uint32(v.Rows), uint32(v.Calls)})
				}
				put(&in, a)
				put(&in, codes)
				for in.Len()%4 != 0 {
					in.WriteByte(0)
				}
				for i := range m {
					for col := range n {
						sum := 0
						for j := range k {
							sum += int(a[i*k+j]) * int(b[j*n+col])
						}
						put(&out, float32(sum))
					}
				}
				count++
				fmt.Printf("lean-%s-%s-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", label, name, k, m, k, n, m*n, safe, overflow, accept, redo, len(plan), depthplan.Calls(plan), prefix, maxCol)
			}
		}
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
