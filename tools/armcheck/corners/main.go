// Command corners writes synthetic sparse mixed differences and
// independent exact answers to a private fixture for the ARMv6 guest.
package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"math/rand/v2"
	"os"
	"slices"

	"fmatrix/corner"
)

type image struct {
	bytes.Buffer
	count uint32
}

func (w *image) word(v uint32) { _ = binary.Write(&w.Buffer, binary.LittleEndian, v) }
func (w *image) wide(v int64) {
	w.word(uint32(v))
	w.word(uint32(uint64(v) >> 32))
}
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (w *image) add(a, b *corner.Matrix, expected []int64) {
	m, k := a.Dims()
	_, n := b.Dims()
	if n > 4096 || len(expected) != m*n {
		panic("guest dimensions")
	}
	got := make([]int64, m*n)
	for _, method := range []func(*corner.Matrix, *corner.Matrix) (*corner.Plan, error){corner.Prepare, corner.PrepareRows, corner.PrepareCols} {
		p := must(method(a, b))
		if p.Mul(got) != nil || !slices.Equal(expected, got) {
			panic("host product mismatch")
		}
		if p.CanVisit() {
			pos := 0
			err := p.Visit(make([]int64, 2*n), func(i int, row []int64) error {
				if i != pos || !slices.Equal(row, expected[i*n:i*n+n]) {
					panic("stream mismatch")
				}
				pos++
				return nil
			})
			if err != nil || pos != m {
				panic("stream size")
			}
		}
	}
	p := must(corner.PrepareSpans(a, b))
	if p.Mul(got, make([]int64, p.WorkLen())) != nil || !slices.Equal(expected, got) {
		panic("span product mismatch")
	}
	w.count++
	w.word(uint32(28 + 16*(a.Count()+b.Count())))
	w.word(uint32(m * n * 8))
	start := w.Len()
	w.word(0x31434d46)
	for _, x := range []int{m, k, n, a.Count(), b.Count()} {
		w.word(uint32(x))
	}
	for _, matrix := range []*corner.Matrix{a, b} {
		for _, v := range matrix.Entries(nil) {
			w.word(uint32(v.Row))
			w.word(uint32(v.Col))
			w.wide(v.Value)
		}
	}
	w.word(crc32.ChecksumIEEE(w.Bytes()[start:]))
	for _, v := range expected {
		w.wide(v)
	}
}

func (w *image) dense(a, b []int32, m, k, n int) {
	c := make([]int64, m*n)
	for i := range m {
		for j := range n {
			var s int64
			for t := range k {
				s += int64(a[i*k+t]) * int64(b[t*n+j])
			}
			c[i*n+j] = s
		}
	}
	w.add(must(corner.Pack(a, m, k)), must(corner.Pack(b, k, n)), c)
}

func main() {
	w := &image{}
	w.word(0x31434d51)
	w.word(0)
	w.word(0)
	rng := rand.New(rand.NewPCG(885, 221))
	for i := range 50 {
		m, k, n := 1+rng.IntN(37), 1+rng.IntN(41), 1+rng.IntN(39)
		a, b := make([]int32, m*k), make([]int32, k*n)
		for j := range a {
			if i%5 != 0 || j%m == 0 {
				a[j] = int32(rng.IntN(511) - 255)
			}
		}
		for j := range b {
			if i%4 != 0 || j%n == 0 {
				b[j] = int32(rng.IntN(511) - 255)
			}
		}
		w.dense(a, b, m, k, n)
	}
	for _, q := range []int{1, 2, 3, 17, 64, 128, 257, 512} {
		a := make([]int32, q*q)
		for i := range q {
			for j := range q {
				a[i*q+j] = int32(7 + 2*i + 2*j + 2*min(i, j))
			}
		}
		w.dense(a, a, q, q, q)
	}
	w.dense(make([]int32, 13*7), make([]int32, 7*4096), 13, 7, 4096)
	v := []int32{math.MinInt32, math.MaxInt32}
	w.dense(v, v, 2, 1, 2)
	const k = math.MaxInt32
	a := must(corner.New(1, k, []corner.Entry{{Row: 0, Col: 1, Value: 2}}))
	b := must(corner.New(k, 1, []corner.Entry{{Row: k - 2, Col: 0, Value: -10}, {Row: 0, Col: 0, Value: 4}}))
	w.add(a, b, []int64{8*(k-1) - 40})
	if w.Len() > 32<<20 {
		panic("fixture too large")
	}
	binary.LittleEndian.PutUint32(w.Bytes()[4:], uint32(w.Len()))
	binary.LittleEndian.PutUint32(w.Bytes()[8:], w.count)
	if _, err := w.WriteTo(os.Stdout); err != nil {
		panic(err)
	}
}
