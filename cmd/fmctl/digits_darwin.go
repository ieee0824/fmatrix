package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"strconv"
)

var digitsPath = flag.String("digits", "build/optdigits.tes", "UCI Optical Digits test CSV, labels are ignored")

// A is the official test set in file order. B is the transpose of the
// first n rows. The result is a rectangular block of the linear Gram matrix.
func digits(m, k, n int) ([]float32, []float32, error) {
	if k != 64 || max(m, n) > 1797 {
		return nil, nil, fmt.Errorf("digits requires k=64 and m,n<=1797")
	}
	f, e := os.Open(*digitsPath)
	if e != nil {
		return nil, nil, e
	}
	defer f.Close()
	in := csv.NewReader(f)
	in.FieldsPerRecord = 65
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := 0; i < max(m, n); i++ {
		row, e := in.Read()
		if e != nil {
			return nil, nil, e
		}
		for j := 0; j < 64; j++ {
			v, e := strconv.Atoi(row[j])
			if e != nil || v < 0 || v > 16 {
				return nil, nil, fmt.Errorf("invalid intensity at row %d", i)
			}
			if i < m {
				a[i*64+j] = float32(v)
			}
			if i < n {
				b[j*n+i] = float32(v)
			}
		}
	}
	return a, b, nil
}
