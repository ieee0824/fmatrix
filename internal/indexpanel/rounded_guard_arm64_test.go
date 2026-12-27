//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

// Failing to stop at the last pair or reading more than one coefficient
// vector past the final window must fault. Guard both odd and even cases.
func TestRoundedEndOfPage(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			for mode := Linear8; mode <= Ring8; mode++ {
				for _, m := range []int{2, 3, 66, 257} {
					t.Run("guard", func(t *testing.T) {
						cols := bounded(t, streamTestColumns(n, m))
						p, err := PackRounded(cols, m, 128, 16, g, mode)
						if err != nil {
							t.Fatal(err)
						}
						p.mask.words = bounded(t, p.mask.words)
						p.mask.positions = bounded(t, p.mask.positions)
						if mode != Linear8 {
							p.coeff = bounded(t, p.coeff)
						}
						b := bounded(t, windowRight(n+g+m))
						w := bounded(t, make([]uint32, p.WorkLen4()))
						dst := bounded(t, make([]int32, m*4))
						if err := p.Mul4(dst, b, w); err != nil {
							t.Fatal(err)
						}
						ref := make([]int32, m*4)
						for i, x := range cols {
							for c := range 4 {
								ref[i/16*4+c] += int32(b[4*int(x)+c])
							}
						}
						if !slices.Equal(dst, ref) {
							t.Fatal(n, g, mode, m)
						}
						if mode >= Twin8 {
							// Exercise the base NEON fallback even on RDM-capable CPUs.
							id := 6*(int(mode)+2) + g - 3
							if n == 32 {
								id += 3
							}
							clear(dst)
							roundedRows(&dst[0], &p.mask.words[0], &w[0], &p.coeff[0], id)
							if !slices.Equal(dst[:m/2*8], ref[:m/2*8]) {
								t.Fatal("fallback", n, g, mode, m)
							}
							if m&1 != 0 && !slices.Equal(dst[4*(m-1):], []int32{0, 0, 0, 0}) {
								t.Fatal("touched partial pair")
							}
						}
					})
				}
			}
		}
	}
}

// A random set of supports need not visit the very last coefficient.
// Drive every vector of signs in both halves of each pair. A header
// pair covers all positions even when a sign pattern omits some of them.
func TestRoundedEveryCoefficientAtBoundary(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			s := g - 1
			count := 1 << (2 * s)
			cols := streamTestColumns(n, 2)
			for mask := range count {
				for r := range 2 {
					var selected, signs uint32
					at := 0
					need := 16
					for j := range s {
						at += (n + j) / g
						v := uint32(1) << (at - 1)
						signs |= v
						if mask>>(r*s+s-1-j)&1 != 0 {
							selected |= v
							need--
						}
					}
					// Force the last record of the final table too.
					for j := at; j < n-1; j++ {
						selected |= 1 << j
						need--
					}
					for i := range n {
						v := uint32(1) << i
						if selected&v != 0 {
							cols = append(cols, byte(4*i+3))
						} else if signs&v == 0 && need > 0 {
							cols = append(cols, byte(4*i+3))
							need--
						}
					}
					if need != 0 {
						t.Fatal("impossible completion")
					}
				}
			}
			// Also exercise an active position at the end of the 256-row RHS.
			for i, v := range cols {
				cols[i] = byte(255 - 7*(n-1-int(v/4)))
			}
			m := len(cols) / 16
			for _, mode := range []RoundedMode{Round8, RDM8, Twin8, Ring8} {
				t.Run("all", func(t *testing.T) {
					p, err := PackRounded(cols, m, 256, 16, g, mode)
					if err != nil {
						t.Fatal(err)
					}
					visits := make([]bool, count)
					if mode < Twin8 {
						visits = visits[:1<<s]
					}
					for i := 2; i < m; i++ {
						if mode < Twin8 {
							visits[p.mask.words[i]>>(32-s)] = true
						} else if i&1 != 0 {
							visits[p.mask.words[i]>>(32-2*s)] = true
						}
					}
					if slices.Contains(visits, false) {
						t.Fatal("missed a sign window", n, g, mode)
					}
					p.coeff = bounded(t, p.coeff)
					p.mask.words = bounded(t, p.mask.words)
					for extra := 0; extra < 2; extra++ {
						xs := cols
						q := p
						if extra != 0 {
							xs = append(slices.Clone(cols), cols[len(cols)-16:]...)
							q, err = PackRounded(xs, m+1, 256, 16, g, mode)
							if err != nil {
								t.Fatal(err)
							}
							q.mask.words = bounded(t, q.mask.words)
							q.coeff = bounded(t, q.coeff)
						}
						q.mask.positions = bounded(t, q.mask.positions)
						b := bounded(t, append(windowRight(n+g), windowRight(g)...))
						work := bounded(t, make([]uint32, q.WorkLen4()))
						out := bounded(t, make([]int32, (m+extra)*4))
						if err := q.Mul4(out, b, work); err != nil {
							t.Fatal(err)
						}
						ref := make([]int32, len(out))
						for i, x := range xs {
							for c := range 4 {
								ref[4*(i/16)+c] += int32(b[4*int(x)+c])
							}
						}
						if !slices.Equal(out, ref) {
							t.Fatal("last record", n, g, mode, extra)
						}
					}
				})
			}
		}
	}
}
