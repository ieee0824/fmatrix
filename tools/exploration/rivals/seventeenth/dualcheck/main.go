// Profile the four dual objectives and the five variable controls.
// Read a list of (PMM1 path, m, k), one per line. The independent
// verifier in audit.go is linked in the complete package.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"time"

	"fmatrix/internal/indexpanel"
)

type predictor interface {
	Bytes() int
	WorkLen4() int
	Corrections() int
	Span() int
	Encoded() bool
	Mul4(dst []int32, b []int8, w []uint32) error
}

var audit func([]int8, int, int, int, int, int, predictor)

func prepare(id int, x []int8, m, k int) (predictor, error) {
	mode := indexpanel.AxisMin
	if id == 1 || id == 3 || id == 6 || id == 8 {
		mode = indexpanel.AxisWork
	}
	switch id {
	case 0, 1:
		return indexpanel.PackRaggedGuarded(x, m, k, mode)
	case 2, 3:
		return indexpanel.PackLeftGuarded(x, m, k, mode)
	case 4:
		return indexpanel.PackInside(x, m, k, indexpanel.InsideEither)
	case 5, 6:
		return indexpanel.PackDual(x, m, k, mode)
	case 7, 8:
		return indexpanel.PackDualInside(x, m, k, mode)
	}
	panic("unknown method")
}

func main() {
	input := bufio.NewReader(os.Stdin)
	for {
		var path string
		var m, k int
		if _, err := fmt.Fscan(input, &path, &m, &k); err == io.EOF {
			break
		} else if err != nil {
			panic(err)
		}
		data, e := os.ReadFile(path)
		if e != nil {
			panic(e)
		}
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(data[64+i])
		}
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = []int8{-128, 127, int8(41*i + 17), int8(i%19 - 9)}[i%4]
		}
		want, got := make([]int32, m*4), make([]int32, m*4)
		for i, v := range x {
			for l := range 4 {
				want[4*(i/k)+l] += int32(v) * int32(b[4*(i%k)+l])
			}
		}
		fmt.Fprint(os.Stderr, path)
		for id := range 9 {
			start := time.Now()
			p, e := prepare(id, x, m, k)
			if e != nil {
				panic(e)
			}
			fmt.Fprint(os.Stderr, " ", time.Since(start).Round(time.Millisecond))
			n, w := p.Bytes(), p.WorkLen4()
			if p.Encoded() != (p.Span() != 0) {
				panic("inconsistent route")
			}
			if e := p.Mul4(got, b, make([]uint32, w)); e != nil {
				panic(e)
			}
			for i, v := range got {
				if v != want[i] {
					panic(fmt.Sprint(path, id, " output ", i, v, want[i]))
				}
				got[i] = 0x777777
			}
			digits := 0
			if z, ok := p.(*indexpanel.InsidePlan); ok && z.HasDigits() {
				digits = 1
			}
			if audit != nil && id >= 5 && p.Encoded() {
				unit, c := 9, 3
				if id >= 7 {
					unit = 1
				}
				if id%2 == 0 {
					c = 11
				}
				audit(x, m, k, p.Span(), unit, c, p)
			}
			fmt.Print(n, " ", 4*w, " ", p.Corrections(), " ", p.Span(), " ", digits, " ")
		}
		verdict, err := indexpanel.GuardResults(x, m, k)
		if err != nil {
			panic(err)
		}
		fmt.Println(verdict)
		fmt.Fprintln(os.Stderr)
	}
}
