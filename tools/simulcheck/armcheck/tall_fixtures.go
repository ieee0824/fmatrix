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

	"fmatrix/internal/depthplan"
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
	fmt.Println("case,m,k,n,answers,unit,bands,calls,require_overflow,require_accept,require_repair")
	for _, z := range [][4]int{{127, 37, 10, 1}, {128, 512, 15, 8}, {192, 1024, 5, 8}, {96, 2048, 15, 16}, {128, 3072, 10, 16}} {
		m, k, n, u := z[0], z[1], z[2], z[3]
		s := depthplan.Shape{Rows: m, Cols: 2 * (n / 5), Inner: k, Words: int64(m * n)}
		opt := depthplan.Calls(s.Shortest())
		grid := depthplan.Calls(s.ShortestOn(u, u))
		plans := [][]depthplan.Band{s.FewestBands(opt), s.FewestBands(opt + 1), s.RootBands(), s.FewestOn(grid, u, u)}
		for kind, name := range []string{"random", "aligned", "cancel", "zeros"} {
			rng := rand.New(rand.NewPCG(610103, uint64(k)))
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
			shape := (kind + int(count/4)) % 4
			plan, unit := plans[shape], 1
			if shape == 3 {
				unit = u
			}
			if len(plan) == 0 {
				panic("missing band plan")
			}
			put(&src, [8]uint32{3, uint32(m), uint32(k), uint32(n), uint32(kind), uint32(over), uint32(accept), uint32(redo)})
			put(&src, a)
			put(&src, b)
			for src.Len()%4 != 0 {
				src.WriteByte(0)
			}
			put(&src, [2]uint32{uint32(len(plan)), uint32(unit)})
			for _, v := range plan {
				put(&src, [2]uint32{uint32(v.Rows), uint32(v.Calls)})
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
			fmt.Printf("%s-%s-%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", []string{"tall", "more", "roots", "grid"}[shape], name, k, m, k, n, m*n, unit, len(plan), depthplan.Calls(plan), over, accept, redo)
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
