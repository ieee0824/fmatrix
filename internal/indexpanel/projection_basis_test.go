//go:build !armprobe

package indexpanel

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare with integer elimination scanning columns in increasing order.
// This retains integer multiples of differences, without any division or
// choice based on divisibility by two.
func rankByRows(rows [][]byte, k int) int {
	bases := make([][]big.Int, k)
	rank := 0
	var zero [256]bool
	for _, j := range rows[0] {
		zero[j] = true
	}
	var a, b, tmp, gcd, div big.Int
	for _, r := range rows[1:] {
		var present [256]bool
		for _, j := range r {
			present[j] = true
		}
		row := make([]big.Int, k)
		for col := range k {
			if zero[col] != present[col] {
				x := int64(1)
				if zero[col] {
					x = -1
				}
				row[col].SetInt64(x)
			}
		}
		for i := range k {
			if row[i].Sign() == 0 {
				continue
			}
			if bases[i] == nil {
				bases[i] = row
				rank++
				break
			}
			a.Set(&row[i])
			b.Set(&bases[i][i])
			gcd.SetInt64(0)
			for j := i; j < k; j++ {
				row[j].Mul(&row[j], &b)
				row[j].Sub(&row[j], tmp.Mul(&bases[i][j], &a))
				gcd.GCD(nil, nil, &gcd, &row[j])
			}
			if gcd.Sign() != 0 {
				div.Set(&gcd)
				for j := i + 1; j < k; j++ {
					row[j].Quo(&row[j], &div)
				}
			}
		}
	}
	return rank
}

func TestProjectionIndependentOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(390021, 40958))
	for round := range 30 {
		k, m := 8+rng.IntN(38), 99
		// Move some of the independent witnesses to the very end.
		n := 1 + rng.IntN(min(k, 32))
		rows := make([][]byte, m)
		for i := 0; i <= n; i++ {
			for j := range k {
				if rng.IntN(3) != 0 {
					rows[m-1-i] = append(rows[m-1-i], byte(j))
				}
			}
		}
		for i := 0; i < m-n-1; i++ {
			rows[i] = rows[m-1-rng.IntN(n/2+1)]
		}
		q := rankByRows(rows, k)
		var cols []byte
		bounds := []int{0}
		for _, r := range rows {
			cols = append(cols, r...)
			bounds = append(bounds, len(cols))
		}
		plan, err := PackProjectionCSR(cols, bounds, k, 5, round%2 == 0)
		if err != nil || plan.Dimension() != q {
			t.Fatal(round, q, err)
		}
		// Multiplying by the entire identity in groups of four checks
		// every bit of every reconstructed support, including the tail.
		w := make([]uint32, plan.WorkLen4())
		out := make([]int32, m*4)
		for base := 0; base < k; base += 4 {
			b := make([]int8, 4*k)
			for j := base; j < min(k, base+4); j++ {
				b[4*j+j-base] = 1
			}
			if err := plan.Mul4(out, b, w); err != nil {
				t.Fatal(err)
			}
			for i, r := range rows {
				for lane := range 4 {
					v := int32(0)
					if base+lane < k && slices.Contains(r, byte(base+lane)) {
						v = 1
					}
					if out[4*i+lane] != v {
						t.Fatal(round, i, base, lane, q)
					}
				}
			}
		}
	}
}

func TestProjectionCertificateBoundary(t *testing.T) {
	// Each duplicated column contributes exactly two check bits. Break
	// the last duplicate when the packed check covers 62, 64 and 66 bits.
	for _, k := range []int{32, 33, 34} {
		full := make([]byte, k)
		for j := range full {
			full[j] = byte(j)
		}
		c := newProjectionChart(k, full, nil)
		if !c.extend(full) {
			t.Fatal("missing direction")
		}
		v := c.check()
		if v.total != 2*uint(k-1) || (v.small != nil) != (k <= 33) {
			t.Fatal(k, v.total)
		}
		var scratch big.Int
		if !v.contains(nil, &scratch) || !v.contains(full, &scratch) || v.contains(full[:k-1], &scratch) || v.contains(full[1:], &scratch) {
			t.Fatal(k)
		}
	}
	rows := make([][]byte, 201)
	for j := 1; j < 200; j++ {
		rows[j] = []byte{byte((j - 1) % 32)}
	}
	rows[200] = []byte{32}
	checkProjection(t, rows, 33, 33)
}
