// Inspect plans outside the timers. Multiplication by the coordinate
// vectors must recover every bit of A, including positions omitted by
// one chosen four-column right operand.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fmatrix/internal/indexpanel"
)

type kernel interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func verify(name string, p kernel, a []int8, m, k int) {
	b := make([]int8, k*4)
	w := make([]uint32, p.WorkLen4())
	y := make([]int32, 4*m)
	for j := 0; j < k; j += 4 {
		clear(b)
		for t := 0; t < 4 && j+t < k; t++ {
			b[4*(j+t)+t] = 1
		}
		for i := range y {
			y[i] = -19
		}
		if err := p.Mul4(y, b, w); err != nil {
			panic(err)
		}
		for i, v := range y {
			col := j + i%4
			want := int32(0)
			if col < k {
				want = int32(a[i/4*k+col])
			}
			if v != want {
				panic(fmt.Sprintf("%s at row=%d column=%d got=%d expected=%d", name, i/4, col, v, want))
			}
		}
	}
}

func inspect(out *bufio.Writer, path string, priced, fence, routes bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	u := func(pos int) int { return int(binary.LittleEndian.Uint32(data[pos:])) }
	m, k := u(36), u(40)
	if u(0) != 0x314d4d50 || u(4) != len(data) || u(8) != 1 || u(32)+32 != len(data) || u(44) != 4 || k < 1 || k > 128 || m < 1 || m > 65535 || 64+m*k > len(data) {
		panic("invalid PMM1")
	}
	label := strings.TrimSuffix(filepath.Base(path), ".pmm1")
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8(data[i+64])
	}
	if routes {
		inspectRoutes(out, label, a, m, k)
		return
	}
	if fence {
		inspectFence(out, label, a, m, k)
		return
	}
	if priced {
		inspectPriced(out, label, a, m, k)
		return
	}
	for i, name := range []string{"split", "work", "literal", "forward", "signed", "anchor", "delta", "window", "pair", "blend", "count", "prefix"} {
		var p kernel
		var s indexpanel.TranslateStats
		switch i {
		case 0:
			p, err = indexpanel.PackCartesian(a, m, k, indexpanel.CartesianSplit)
		case 1:
			p, err = indexpanel.PackDigits(a, m, k, indexpanel.DigitWork)
		default:
			var q *indexpanel.TranslatePlan
			q, err = indexpanel.PackTranslated(a, m, k, indexpanel.TranslateMode(i-1))
			if err == nil {
				s = q.Stats()
				p = q
			}
		}
		if err != nil {
			panic(err)
		}
		verify(label+" "+name, p, a, m, k)
		fmt.Fprintf(out, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", label, name, p.Bytes(), 4*p.WorkLen4(), s.Records, s.Literals, s.Reversed, s.Subtracted, s.Pairs, s.Raw, s.Adds, s.Reads, s.Longest)
	}
}

func main() {
	out := bufio.NewWriter(os.Stdout)
	files := os.Args[1:]
	priced := len(files) > 0 && files[0] == "--prices"
	fence := len(files) > 0 && files[0] == "--fence"
	routes := len(files) > 0 && files[0] == "--routes"
	if priced || fence || routes {
		files = files[1:]
	}
	fields := "case,method,left_B,work_B,records,literals,reverses,subtracts,alternating,direct_deltas,adds,reads,longest"
	if priced || fence || routes {
		fields += ",lower_B,lower_adds,inspected,capped"
	}
	if fence || routes {
		fields += ",path,digits,blocks,tests,parents,extensions,hits"
	}
	fmt.Fprintln(out, fields)
	for _, path := range files {
		inspect(out, path, priced, fence, routes)
	}
	if err := out.Flush(); err != nil {
		panic(err)
	}
}
