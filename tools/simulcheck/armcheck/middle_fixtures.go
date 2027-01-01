//go:build ignore

// Compute the expected outputs directly. Count successful repairs
// from the true integer carries, without using the check difference
// or the production decoder.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
)

func absolute(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func nearest(x, b int) int {
	if x < 0 {
		return -((-x + (b-1)/2) / b)
	}
	return (x + (b-1)/2) / b
}

func main() {
	type sample struct {
		name string
		k, h int
		kind string
	}
	var tests []sample
	for i, k := range []int{512, 768, 1024, 1152} {
		h := []int{128, 83, 64, 64}[i]
		for _, kind := range []string{"random", "single", "double", "alias", "mass"} {
			tests = append(tests, sample{fmt.Sprintf("%s-%d", kind, k), k, h, kind})
		}
	}
	tests = append(tests, sample{"overlap", 768, 83, "overlap"}, sample{"ties", 512, 128, "ties"}, sample{"tails", 1025, 35, "random"})
	var src, answers bytes.Buffer
	write := func(d *bytes.Buffer, v any) {
		if err := binary.Write(d, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(&src, uint32(len(tests)))
	write(&answers, uint32(0x324d4953))
	fmt.Println("case,m,k,n,checks,answers,fallback,mismatch,singles,unresolved,dots")
	for test, tc := range tests {
		const m = 4
		k, h := tc.k, tc.h
		n := h * 3
		q := (h + middleLength(k) - 1) / middleLength(k)
		if align := (q + 15) &^ 15; 2*align <= h {
			q = align
		}
		a, b := make([]int8, m*k), make([]int8, n*k)
		rng := rand.New(rand.NewPCG(1890553, uint64(test)))
		v := middleChoice(k, 1+(h-1)/q)
		if tc.kind == "random" {
			for i := range a {
				a[i] = int8(rng.IntN(3)) - 1
			}
			for i := range b {
				b[i] = int8(rng.IntN(3)) - 1
			}
		} else {
			for i := range a {
				a[i] = int8(1 - 2*(i/k%2))
			}
			fill := func(col, num int) {
				for l := range absolute(num) {
					b[l*n+col] = 1
					if num < 0 {
						b[l*n+col] = -1
					}
				}
			}
			switch tc.kind {
			case "single":
				fill(0, v[0].b)
				fill(h+1, v[0].c/2+3)
				fill(q+2, -v[1].b)
			case "double":
				fill(0, v[0].b)
				fill(q, v[1].b)
				fill(1, -v[0].b)
				fill(h+1, v[0].c/2+5)
			case "alias", "overlap":
				fill(0, v[0].p*v[0].b)
				fill(h, -v[0].p)
				fill(q, -v[1].b)
				fill(h+q, 1)
				if tc.kind == "overlap" {
					for row := range m {
						clear(a[row*k:][:112])
					}
				}
			case "mass":
				fill(2*h, k)
				fill(h, k)
			case "ties":
				for i, d := range v {
					fill(i*q, d.b/2)
					fill(h+i*q+1, -d.c/2)
					fill(i*q+2, d.b/2+1)
					fill(h+i*q+2, d.c/2)
				}
			}
		}
		write(&src, [3]uint32{uint32(k), uint32(h), uint32(q)})
		write(&src, a)
		write(&src, b)
		for src.Len()%4 != 0 {
			src.WriteByte(0)
		}
		var stats [5]uint32
		if tc.kind == "alias" || tc.kind == "mass" {
			stats[0] = 1
		}
		for row := range m {
			truth, overlap := make([]int, n), make([]int, n)
			for l := range k {
				for col, y := range b[l*n:][:n] {
					x := int(a[row*k+l] * y)
					truth[col] += x
					overlap[col] += absolute(x)
				}
			}
			for _, x := range truth {
				write(&answers, float32(x))
			}
			if stats[0] != 0 {
				continue
			}
			for lane := range q {
				count := 1 + (h-1-lane)/q
				rule := middleChoice(k, count)
				events, amount := 0, 0
				confirmed := true
				for i, d := range rule[:count] {
					index := lane + i*q
					x, y := truth[index], truth[index+h]
					// Translation by an odd integer can switch the
					// tie nearest zero. Compute the full quotients.
					z := x + d.b*(y+d.c*truth[index+2*h])
					low := nearest(z, d.b)
					high := nearest(low, d.c)
					ca, cd := low-y-d.c*truth[index+2*h], high-truth[index+2*h]
					if ca == 0 && cd == 0 {
						continue
					}
					events++
					amount += absolute(ca) + absolute(cd)
					if overlap[index]+absolute(x) >= d.b*d.p || overlap[index+h]+absolute(y)+d.p-1 >= d.c*d.q {
						confirmed = false
					}
				}
				if events != 0 {
					stats[1]++
					if amount == 1 && confirmed {
						stats[2]++
					} else {
						stats[3]++
						stats[4] += 2 * uint32(count)
					}
				}
			}
		}
		write(&answers, stats)
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", tc.name, m, k, n, q, m*n, stats[0], stats[1], stats[2], stats[3], stats[4])
	}
	write(&answers, uint32(0x444e4521))
	if err := os.WriteFile("input.bin", src.Bytes(), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("expected.bin", answers.Bytes(), 0600); err != nil {
		panic(err)
	}
}
