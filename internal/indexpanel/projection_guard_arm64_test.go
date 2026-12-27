//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// Cross the page boundary on any over-read, including the last
// unaligned five-byte record. Fill the tables with arbitrary high bits
// to force halfword wrap before the final widening.
func TestProjectionPairedEndOfPage(t *testing.T) {
	rng := rand.New(rand.NewPCG(8953591, 921733))
	for q := 19; q <= 40; q++ {
		if q == 22 || q == 23 {
			continue
		}
		strides := []int{40}
		if q <= 32 {
			strides = []int{32}
		}
		if q < 32 {
			strides = append(strides, q)
		}
		first := 3
		if q < 22 {
			strides = []int{24}
			first = 2
		}
		for _, stride := range strides {
			for g := first; g < first+3; g++ {
				block := 2
				if stride < 32 {
					block = 4
					if stride%2 != 0 {
						block = 8
					}
				}
				for _, m := range []int{block, block * 3} {
					t.Run(fmt.Sprintf("%d-%d-%d-%d", q, stride, g, m), func(t *testing.T) {
						n := (g + q%g) << (q / g)
						w := bounded(t, make([]uint32, n*2))
						data := bounded(t, make([]byte, m*stride/8))
						dst := bounded(t, make([]int32, 4*m))
						for j := range w {
							w[j] = rng.Uint32()
						}
						want := make([]int32, len(dst))
						for test := range 5 {
							for j := range data {
								data[j] = byte(rng.Uint32())
								if test == 0 {
									data[j] = 255
								}
								if test == 1 {
									data[j] = 0
								}
							}
							for i := range m {
								at, base := i*stride, 0
								var v [4]uint16
								for j := range g {
									width := (q + j) / g
									index := 0
									for l := range width {
										index |= int(data[at/8]>>(at%8)&1) << l
										at++
									}
									for c := range 4 {
										v[c] += uint16(w[2*(base+index)+c/2] >> ((c % 2) * 16))
									}
									base += 1 << width
								}
								for c := range 4 {
									want[4*i+c] = int32(int16(v[c]))
								}
							}
							if pairedNative(dst, data, w, m, q, g, stride) != m || !slices.Equal(dst, want) {
								t.Fatal(test)
							}
						}
					})
				}
			}
		}
	}
}
