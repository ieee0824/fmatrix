package fixture

import (
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
)

// Chess uses the original 36 board features in the order given by
// kr-vs-kp.names, ignoring the final outcome. Numeric coding is a
// preprocessing choice, not a claim about chess distances or win rates.
func Chess(m, k, n int) ([]float32, []float32, error) {
	data, err := os.ReadFile("build/kr-vs-kp.data")
	if err != nil {
		return nil, nil, fmt.Errorf("run sh tools/chess.sh: %w", err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != "70a5540902b4063d3977d3e820ac5b9fe5624eb5d93709eee5d50d7a94fca205" {
		return nil, nil, fmt.Errorf("unexpected UCI chess data checksum")
	}
	return parseChess(strings.NewReader(string(data)), m, k, n)
}

func parseChess(src io.Reader, m, k, n int) ([]float32, []float32, error) {
	if k != 36 || min(m, n) < 1 || max(m, n) > 3196 {
		return nil, nil, fmt.Errorf("chess requires k=36 and 1<=m,n<=3196")
	}
	a, b := make([]float32, m*k), make([]float32, k*n)
	r := csv.NewReader(src)
	r.FieldsPerRecord = 37
	for i := 0; i < max(m, n); i++ {
		row, err := r.Read()
		if err != nil {
			return nil, nil, err
		}
		for j, s := range row[:36] {
			domain := "ft"
			switch j {
			case 12:
				domain = "gl"
			case 14:
				domain = "bnw"
			case 35:
				domain = "nt"
			}
			index := strings.Index(domain, s)
			if len(s) != 1 || index < 0 {
				return nil, nil, fmt.Errorf("unknown feature at %d,%d", i, j)
			}
			v := float32(2*index)/float32(len(domain)-1) - 1
			if i < m {
				a[i*k+j] = v
			}
			if i < n {
				b[j*n+i] = v
			}
		}
	}
	return a, b, nil
}
