//go:build ignore

// Construct an integer reference without using the guest packing,
// reciprocal, check-row builder, discrepancy decoder or plan selection.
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
	cases := []struct {
		name    string
		m, k, n int
	}{
		{"unit", 1, 1, 1}, {"tiny", 7, 37, 19}, {"gap2", 3, 128, 7}, {"invisible", 3, 510, 9},
		{"first", 15, 511, 65}, {"last", 17, 512, 33}, {"middle", 13, 513, 17},
		{"random", 23, 640, 53}, {"filled", 24, 768, 33}, {"boundary", 14, 769, 43},
		{"random", 17, 1024, 63}, {"ends", 18, 1024, 17}, {"partial", 7, 1025, 15},
		{"partial", 11, 1399, 13}, {"partial", 8, 2047, 7}, {"fallback", 17, 2047, 11},
		{"dense", 6, 512, 37}, {"zeros", 19, 768, 31}, {"fallback", 3, 2047, 1},
		{"random", 41, 288, 33}, {"dense", 36, 512, 31}, {"dense", 38, 768, 7},
		{"dense", 27, 1024, 17}, {"random", 39, 1024, 19}, {"partial", 17, 2047, 11},
		{"pairboundary", 6, 768, 1},
	}
	var input, expected bytes.Buffer
	write := func(w *bytes.Buffer, v any) {
		if err := binary.Write(w, binary.LittleEndian, v); err != nil {
			panic(err)
		}
	}
	write(&input, uint32(len(cases)))
	write(&expected, uint32(0x324d4953))
	fmt.Println("case,m,k,n,mod,per,packets,fallback,expected,centered,suspect,changed,dots,answers")
	for id, c := range cases {
		m, k, n := c.m, c.k, c.n
		h := (m + 2) / 3
		rng := rand.New(rand.NewPCG(57812, uint64(id+1)))
		a, b := make([]int8, m*k), make([]int8, k*n)
		switch c.name {
		case "pairboundary":
			for i, v := range []int{-633, -163, 636, 1, 367, 617} {
				for j := range max(v, -v) {
					a[i*k+j] = 1
					if v < 0 {
						a[i*k+j] = -1
					}
				}
			}
			for j := range b {
				b[j] = 1
			}
		case "gap2", "invisible":
			// Modulus 3 lowers 255 to 253. (127,125) then decodes
			// as (-126,126) and loses exactly two units of energy.
			for i := range k {
				if c.name != "gap2" || i < 127 {
					a[i] = 1
				}
				if c.name == "gap2" && i < 125 {
					a[k+i] = 1
				}
				b[i*n+n-1] = 1
			}
		case "zeros":
		case "fallback", "dense":
			for i := range a {
				a[i] = 1 - 2*int8(i/k%2)
			}
			for i := range b {
				b[i] = 1 - 2*int8(i%n%2)
			}
		case "first", "last", "middle", "filled", "boundary", "ends", "partial":
			width := (k + 1) / 2
			if c.name == "partial" {
				width = k / 5
			}
			if c.name == "ends" {
				width = 681
			}
			if c.name == "filled" {
				width = 498
			}
			if c.name == "first" || c.name == "last" {
				width = 401
			}
			for i := range a {
				row := i / k
				if row >= 2*h || i%k < width && (c.name != "first" || row%h == 0) && (c.name != "last" || row%h == h-1) {
					a[i] = 1 - 2*int8(row%2)
				}
			}
			for i := range b {
				col := i % n
				if col%4 != 1 {
					b[i] = 1 - 2*int8(col%2)
				}
			}
		default:
			for i := range a {
				a[i] = int8(rng.IntN(3)) - 1
			}
			for i := range b {
				b[i] = int8(rng.IntN(3)) - 1
			}
		}
		write(&input, [3]uint32{uint32(m), uint32(k), uint32(n)})
		write(&input, a)
		write(&input, b)
		for input.Len()%4 != 0 {
			input.WriteByte(0)
		}
		mod, per := 3, 5
		if k > 512 {
			mod, per = 4, 4
		}
		if k > 768 {
			mod, per = 6, 3
		}
		if k > 1024 {
			per = 2
		}
		packets := (h + per - 1) / per
		weight := make([]int, 3*h)
		answers := make([]int, 3*h*n)
		for i := range m {
			for j, x := range a[i*k:][:k] {
				if x != 0 {
					weight[i]++
				}
				for col, v := range b[j*n:][:n] {
					answers[i*n+col] += int(x) * int(v)
				}
			}
		}
		bases := make([]int, h)
		fallback := false
		for i := range h {
			for d := 255; d >= 65; d -= 2 {
				if mod%3 == 0 && d%3 == 0 {
					continue
				}
				if weight[i]+d*weight[i+h]+d*d*weight[i+2*h] <= (1<<24)-512 {
					bases[i] = d
					break
				}
			}
			if bases[i] == 0 {
				panic("unsafe")
			}
			if max(weight[i], weight[i+h])+bases[i]/2+4 >= mod*bases[i] {
				fallback = true
			}
		}
		var truth, seen int64
		var changed, suspect, dots int
		mag := func(x int) int { return max(x, -x) }
		if !fallback {
			for group := range packets {
				start, end := group*per, min(h, (group+1)*per)
				for col := range n {
					last := start - 1
					for i := start; i < end; i++ {
						x, y := answers[i*n+col], answers[(i+h)*n+col]
						d := bases[i]
						carry := int(math.Round(float64(x) / float64(d)))
						r := x - carry*d
						s := y + carry - int(math.Round(float64(y+carry)/float64(d)))*d
						truth += int64(x*x + y*y)
						seen += int64(r*r + s*s)
						if r != x || s != y {
							last = i
							changed++
						}
					}
					if last >= start {
						suspect++
					}
					// Every digit through the last mismatch must be
					// visited. Count ambiguity using the TRUE value.
					for i := start; i <= last; i++ {
						for _, row := range []int{i, i + h} {
							if mag(answers[row*n+col])+weight[row] >= mod*bases[i] {
								dots++
							}
						}
					}
				}
			}
		}
		if (truth == seen) != (changed == 0) || truth < seen {
			panic("invalid certificate")
		}
		if c.name == "gap2" && truth-seen != 2 {
			panic("lost small deficit")
		}
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d,%d\n", c.name, m, k, n, mod, per, packets, fallback, truth, seen, suspect, changed, dots, m*n)
		flag := uint32(0)
		if fallback {
			flag = 1
		}
		write(&expected, flag)
		write(&expected, uint64(seen))
		write(&expected, [3]uint32{uint32(suspect), uint32(changed), uint32(dots)})
		// An independent copy of the same result for each algorithm.
		for range 2 {
			for _, x := range answers[:m*n] {
				write(&expected, math.Float32bits(float32(x)))
			}
		}
	}
	write(&expected, uint32(0x444e4521))
	for file, contents := range map[string]*bytes.Buffer{"input.bin": &input, "expected.bin": &expected} {
		if err := os.WriteFile(file, contents.Bytes(), 0600); err != nil {
			panic(err)
		}
	}
}
