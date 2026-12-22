// Command dottrace models ARM1176's separate FP32 multiply and add rounding.
// Its stand-alone reference has no knowledge of the wire representation.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
)

func read(path string, n int) []float32 {
	b, e := os.ReadFile(path)
	if e != nil {
		panic(e)
	}
	if len(b) != 4*n {
		panic("bad size")
	}
	a := make([]float32, n)
	for i := range a {
		u := binary.LittleEndian.Uint32(b[4*i:]) & 0x7fffffff
		if !inRange(u) {
			panic("non-normal input")
		}
		a[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return a
}
func inRange(abs uint32) bool { return abs == 0 || abs >= 0x00800000 && abs < 0x7f800000 }

type stats struct {
	result              []byte
	worst               float64
	row, col, fail, bad int
}

func dot(a, b []float32, m, k, n, d int) stats {
	out := stats{result: make([]byte, m*n*4)}
	for i := range m {
		for col := 0; col < n; col += 96 {
			w := min(n-col, 96)
			var total [96]float32
			var ref, norm [96]float64
			for off := 0; off < k; off += d {
				var partial [96]float32
				for l := off; l < min(k, off+d); l++ {
					x := a[i*k+l]
					for j, y := range b[l*n+col : l*n+col+w] {
						prod := float64(x) * float64(y)
						norm[j] += math.Abs(prod)
						ref[j] += prod
						t := float32(x * y)
						v := float32(partial[j] + t)
						// A product may also underflow all the way to zero.
						if t == 0 && prod != 0 || !inRange(math.Float32bits(t)&0x7fffffff) || !inRange(math.Float32bits(v)&0x7fffffff) {
							out.bad++
						}
						partial[j] = v
					}
				}
				for j := range w {
					total[j] = float32(total[j] + partial[j])
					if !inRange(math.Float32bits(total[j]) & 0x7fffffff) {
						out.bad++
					}
				}
			}
			for j, y := range total[:w] {
				binary.LittleEndian.PutUint32(out.result[4*(i*n+col+j):], math.Float32bits(y))
				e := math.Abs(ref[j]-float64(y)) / max(norm[j], 1e-30)
				if e > out.worst {
					out.worst, out.row, out.col = e, i, col+j
				}
				if !(e <= 2e-5) {
					out.fail++
				}
			}
		}
	}
	return out
}
func main() {
	m := flag.Int("m", 0, "rows of X")
	k := flag.Int("k", 0, "dot length")
	n := flag.Int("n", 0, "output columns")
	left := flag.String("a", "", "row-major input file")
	right := flag.String("b", "", "row-major right file")
	flag.Parse()
	if min(*m, *k, *n) <= 0 || max(*m, *k, *n) > 8192 || len(flag.Args()) == 0 {
		panic("need m,k,n and positive reduction lengths")
	}
	a, b := read(*left, (*m)*(*k)), read(*right, (*k)*(*n))
	w := csv.NewWriter(os.Stdout)
	must := func(e error) {
		if e != nil {
			panic(e)
		}
	}
	must(w.Write([]string{"m", "k", "n", "depth", "stages", "gamma", "max_norm_error", "row", "col", "over_limit", "range_violations", "sha256"}))
	for _, v := range flag.Args() {
		d, e := strconv.Atoi(v)
		if e != nil || d < 1 || d > *k {
			panic("invalid depth")
		}
		s := dot(a, b, *m, *k, *n, d)
		stages := d + (*k+d-1)/d - 1
		gamma := float64(stages) / float64((1<<24)-stages)
		if s.bad > 0 || s.worst > gamma+1e-11 {
			panic("outside normal model")
		}
		must(w.Write([]string{strconv.Itoa(*m), strconv.Itoa(*k), strconv.Itoa(*n), v, strconv.Itoa(stages),
			fmt.Sprintf("%.12g", gamma), fmt.Sprintf("%.12g", s.worst), strconv.Itoa(s.row), strconv.Itoa(s.col),
			strconv.Itoa(s.fail), strconv.Itoa(s.bad), fmt.Sprintf("%x", sha256.Sum256(s.result))}))
		w.Flush()
		must(w.Error())
	}
}
