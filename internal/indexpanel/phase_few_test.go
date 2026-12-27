//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFewPhaseEverySupport(t *testing.T) {
	var split [8][]byte
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			for j := range split {
				split[j] = split[j][:0]
			}
			for i := 0; i < len(cols); i += 16 {
				x, _, ok := foldMask((*[16]byte)(cols[i:]))
				if !ok {
					t.Fatal("row")
				}
				j := x / 16
				split[j] = append(split[j], cols[i:i+16]...)
			}
			for _, slice := range split {
				if len(slice) == 0 {
					continue
				}
				for _, batch := range []int{1, 4} {
					p, err := PackFewPhases(slice, len(slice)/16, 128, 16, batch)
					if err != nil {
						t.Fatal(err)
					}
					checkLocalProduct(t, "few", p, slice, rot+count)
				}
			}
		})
	}
}

func TestFewPhaseStarts(t *testing.T) {
	samples := []struct {
		starts []int
		charge int
	}{
		{[]int{38}, 397}, {[]int{0, 1, 125, 126, 127}, 909},
		{[]int{126, 0, 2, 5, 10}, 1044}, {[]int{0, 9, 18, 27, 36}, 1449},
		{[]int{0, 18, 36, 64, 91}, 1985}, {[]int{115, 121, 125, 1, 8}, 1179},
		{[]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120}, 134*17 + 128*16 + 16},
	}
	rng := rand.New(rand.NewPCG(81, 827))
	for n := 1; n <= 16; n++ {
		for range 24 {
			samples = append(samples, struct {
				starts []int
				charge int
			}{rng.Perm(128)[:n], 0})
		}
	}
	for _, sample := range samples {
		cols := phaseSupports(sample.starts)
		m := len(cols) / 16
		for _, batch := range []int{1, 4} {
			p, err := PackFewPhases(cols, m, 128, 16, batch)
			if err != nil || p.Bytes() != 4*m+17 || p.WorkLen4()*4 != 6*(256+128*batch) {
				t.Fatal(err, sample)
			}
			charge, stages := fewScore(&p.bins, batch)
			if charge > 397*len(sample.starts) || stages > len(sample.starts) || sample.charge != 0 && charge != sample.charge {
				t.Fatal(sample, charge, stages)
			}
			checkLocalProduct(t, "few", p, cols, m)
			checkLocalInvalid(t, p, m)
			dst, w, b := make([]int32, 4*m), make([]uint32, p.WorkLen4()), make([]int8, 512)
			before := slices.Clone(p.rows.data)
			for _, x := range []int8{-128, 127} {
				for i := range b {
					b[i] = x
				}
				if err := p.Mul4(dst, b, w); err != nil {
					t.Fatal(err)
				}
				for _, v := range dst {
					if v != 16*int32(x) {
						t.Fatal(sample, x, v)
					}
				}
				if !slices.Equal(before, p.rows.data) {
					t.Fatal("modified left")
				}
			}
		}
	}
	cols := phaseSupports(rng.Perm(128)[:17])
	if _, err := PackFewPhases(cols, len(cols)/16, 128, 16, 1); err != ErrShape {
		t.Fatal("17 starts")
	}
	for _, batch := range []int{-1, 0, 2, 3, 5} {
		if _, err := PackFewPhases(cols[:16], 1, 128, 16, batch); err != ErrShape {
			t.Fatal(batch)
		}
	}
	invalid := phaseSupports([]int{0})
	invalid[15] = 24
	if _, err := PackFewPhases(invalid[:16], 1, 128, 16, 4); err != ErrShape {
		t.Fatal("bad span")
	}
}
