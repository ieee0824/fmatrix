//go:build ignore

// Compute the plans on the host and feed the guest only cuts, inputs
// and requirements. The independent oracle never uses a cut.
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
	fmt.Println("case,m,k,n,answers,bands,calls,right_rows,moved_rows,require_overflow,require_accept,require_repair")
	for _, z := range [][3]int{{127, 37, 10}, {160, 48, 10}, {196, 96, 20}, {244, 114, 15}, {129, 161, 10}, {128, 512, 15}, {192, 1024, 5}, {96, 2048, 15}, {128, 3072, 10}} {
		m, k, n := z[0], z[1], z[2]
		plans := turnOrders(m, k, n)
		for kind, name := range []string{"random", "aligned", "cancel", "zeros"} {
			rng := rand.New(rand.NewPCG(612103, uint64(k)))
			a, b := make([]int8, m*k), make([]int8, k*n)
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
					over, redo = 1, 1
				}
			}
			if kind == 3 {
				clear(a)
				accept = 1
			}
			if kind == 0 && k <= 2048 {
				accept = 1
			}
			shape := (kind + int(count/4)) % len(plans)
			if k < 100 && kind == 0 {
				shape = 0
			}
			plan := plans[shape]
			put(&src, [8]uint32{4, uint32(m), uint32(k), uint32(n), uint32(kind), uint32(over), uint32(accept), uint32(redo)})
			put(&src, a)
			put(&src, b)
			for src.Len()%4 != 0 {
				src.WriteByte(0)
			}
			put(&src, uint32(len(plan.calls)))
			for _, a := range plan.calls {
				add := uint32(0)
				if a.add {
					add = 1
				}
				put(&src, [10]uint32{uint32(a.begin), uint32(a.rows), uint32(a.at), uint32(a.d), uint32(a.lo), uint32(a.hi), uint32(a.old), uint32(a.offset), uint32(a.keep), add})
			}
			for row := range m {
				for col := range n {
					sum := 0
					for j := range k {
						sum += int(a[row*k+j]) * int(b[j*n+col])
					}
					put(&ans, float32(sum))
				}
			}
			count++
			fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", plan.name, name, k, m, k, n, m*n, plan.bands, len(plan.calls), plan.reads, plan.moves, over, accept, redo)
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
