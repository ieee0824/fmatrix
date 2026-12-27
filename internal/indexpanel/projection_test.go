//go:build !armprobe

package indexpanel

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkProjection(t *testing.T, rows [][]byte, k, rank int) {
	t.Helper()
	var cols []byte
	ends := []int{0}
	for _, r := range rows {
		cols = append(cols, r...)
		ends = append(ends, len(cols))
	}
	m := len(rows)
	rng := rand.New(rand.NewPCG(uint64(k), uint64(rank)))
	b := make([]int8, k*4+1)[1:]
	out := make([]int32, m*4+1)[1:]
	ref := make([]int32, m*4)
	for _, compact := range []bool{false, true} {
		for g := 1; g <= 5; g++ {
			p, err := PackProjectionCSR(cols, ends, k, g, compact)
			if rank > 16*g || rank > 32 {
				if err != ErrShape {
					t.Fatal("unsupported", g, rank, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(k, g, rank, err)
			}
			if p.Dimension() != rank {
				t.Fatal("dimension", k, g, rank, p.Dimension())
			}
			left := 4 * m
			if compact {
				left = (rank*m + 7) / 8
			}
			if rank == 0 {
				left = 0
			}
			if p.Bytes() != left+2*(rank+2)+4*len(p.terms) || cap(p.bits) != len(p.bits) || cap(p.terms) != len(p.terms) {
				t.Fatal("bytes")
			}
			w := make([]uint32, p.WorkLen4()+1)[1:]
			if p.Mul4(out[:len(out)-1], b, w) != ErrShape || p.Mul4(out, b[:len(b)-1], w) != ErrShape || len(w) > 0 && p.Mul4(out, b, w[1:]) != ErrShape {
				t.Fatal("shape")
			}
			for trial := range 5 {
				for i := range b {
					b[i] = int8(rng.Uint32())
					if trial < 2 {
						b[i] = []int8{-128, 127}[trial]
					}
					if trial == 2 {
						b[i] = []int8{-128, 127}[(i/4)%2]
					}
				}
				for i := range w {
					w[i] = rng.Uint32()
				}
				clear(ref)
				for i, row := range rows {
					for _, v := range row {
						for c := range 4 {
							ref[4*i+c] += int32(b[4*int(v)+c])
						}
					}
				}
				if err := p.Mul4(out, b, w); err != nil || !slices.Equal(out, ref) {
					t.Fatal("product", k, m, g, rank, trial, compact, err)
				}
				paired := p.Paired()
				for i := range out {
					out[i] = ^ref[i]
				}
				if paired.Mul4(out, b, w) != nil || !slices.Equal(out, ref) {
					t.Fatal("paired product", k, m, g, rank, trial, compact)
				}
				if trial == 0 && testing.AllocsPerRun(2, func() {
					if paired.Mul4(out, b, w) != nil {
						panic("invalid")
					}
				}) != 0 {
					t.Fatal("paired allocation")
				}
			}
			if testing.AllocsPerRun(2, func() {
				if p.Mul4(out, b, w) != nil {
					panic("bad shape")
				}
			}) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestProjectionDimensions(t *testing.T) {
	for _, q := range []int{0, 1, 2, 4, 5, 7, 8, 9, 10, 12, 13, 15, 16, 17, 20, 23, 24, 25, 27, 28, 29, 30, 31, 32, 33} {
		rows := [][]byte{nil}
		for j := 0; j < q; j++ {
			rows = append(rows, []byte{byte(2 * j), byte(2*j + 1)})
		}
		// As the number of duplicate columns increases, the packed checking equations exercise
		// both the one-word and arbitrary-precision paths.
		for i := len(rows); i < 131; i++ {
			var row []byte
			for j := range q {
				if (i*17+j*5)%9 < 4 {
					row = append(row, byte(2*j), byte(2*j+1))
				}
			}
			rows = append(rows, row)
		}
		checkProjection(t, rows, 192, q)
	}
}

func TestProjectionConstantAndLateWitness(t *testing.T) {
	full := make([]byte, 256)
	for i := range full {
		full[i] = byte(i)
	}
	checkProjection(t, [][]byte{full, full, full}, 256, 0)
	checkProjection(t, [][]byte{nil, full, nil, full}, 256, 1)
	rows := make([][]byte, 133)
	for j := range rows {
		if j&1 != 0 {
			rows[j] = full
		}
	}
	rows[81] = []byte{75}
	rows[132] = []byte{75, 200}
	checkProjection(t, rows, 256, 3)
}

func TestProjectionRational(t *testing.T) {
	// All 18 supports satisfying |S|=5 and 2|S_B|+5|S_C|=10.
	var rows [][]byte
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			for omitted := range 4 {
				row := []byte{}
				for a := range 4 {
					if a != omitted {
						row = append(row, byte(a))
					}
				}
				rows = append(rows, append(row, byte(10+i), byte(10+j)))
			}
		}
	}
	for omitted := range 6 {
		row := []byte{}
		for j := range 6 {
			if j != omitted {
				row = append(row, byte(4+j))
			}
		}
		rows = append(rows, row)
	}
	if len(rows) != 18 {
		t.Fatal(len(rows))
	}
	checkProjection(t, append(append(slices.Clone(rows), rows...), rows...), 13, 11)
	var cols []byte
	for _, r := range rows {
		cols = append(cols, r...)
	}
	p, err := PackProjection(cols, len(rows), 13, 5, 3, true)
	if err != nil || p.Dimension() != 11 {
		t.Fatal(err)
	}
	fractional := false
	for _, v := range p.terms {
		if v.scale != 0 && v.scale != 1 && v.scale != 65535 {
			fractional = true
		}
	}
	if !fractional {
		t.Fatal("non-integral basis expected")
	}
	for _, d := range []int64{1, 3, 5, 257, 65535, 65537} {
		for _, x := range []int64{-300001, -5, 0, 1, 7, 82} {
			if projectionResidue(big.NewRat(x, d))*uint16(d) != uint16(x) {
				t.Fatal(d, x)
			}
		}
	}
}

func TestProjectionErrors(t *testing.T) {
	if (&Projection{}).Mul4(nil, nil, nil) != ErrShape || (*Projection)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	for _, ends := range [][]int{nil, {0}, {1, 1}, {0, -1, 2}, {0, 3, 2}, {0, 1}} {
		if _, err := PackProjectionCSR([]byte{0, 1}, ends, 2, 3, true); err != ErrShape {
			t.Fatal(ends)
		}
	}
	for _, cols := range [][]byte{{1, 0}, {1, 1}, {0, 2}} {
		if _, err := PackProjectionCSR(cols, []int{0, 2}, 2, 3, false); err != ErrShape {
			t.Fatal(cols)
		}
	}
	for _, g := range []int{0, 6} {
		if _, err := PackProjection(nil, 2, 128, 0, g, true); err != ErrShape {
			t.Fatal(g)
		}
	}
}
