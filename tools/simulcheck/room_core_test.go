package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent dynamic program using live matrix sizes. Try all
// possible next panels; do not reuse the greedy step or fits().
func TestRoomSchedule(t *testing.T) {
	ok, no := 0, 0
	for m := 1; m <= 40; m++ {
		for n := 5; n <= 75; n += 5 {
			for k := 1; k <= 2*m; k++ {
				v := newRoom(m, k, n)
				for _, capRows := range []int{m, 9} {
					if capRows == m {
						best := 0
						for b := 1; b <= m; b++ {
							works := true
							for r := m; r > 0; r -= b {
								rows := min(r, b)
								if v.l*k+rows*k+(m-r+rows)*v.l > m*n {
									works = false
									break
								}
							}
							if works {
								best = b
							}
						}
						if v.uniform() != best {
							t.Fatal(v, v.uniform(), best)
						}
					}
					dp := make([]int, m+1)
					for r := 1; r <= m; r++ {
						dp[r] = m + 1
						for b := 1; b <= min(r, capRows); b++ {
							if v.l*k+b*k+(m-r+b)*v.l <= m*n {
								dp[r] = min(dp[r], 1+dp[r-b])
							}
						}
					}
					if !v.fits() {
						if dp[m] <= m {
							t.Fatal(v, capRows, dp)
						}
						no++
						continue
					}
					count := 0
					for r := m; r > 0; {
						b := v.next(r, false, capRows)
						if b < 1 || b > min(capRows, r) || k*(b+v.l)+(m-r+b)*v.l > m*n {
							t.Fatal(v, r, b)
						}
						r -= b
						count++
					}
					if dp[m] != count {
						t.Fatal(v, count, dp)
					}
					ok++
				}
			}
		}
	}
	v := newRoom(1440, 2048, 1440)
	if v.uniform() != 34 {
		t.Fatal(v.uniform())
	}
	for _, fixed := range []bool{false, true} {
		var rows []int
		for r := v.m; r > 0; {
			b := v.next(r, fixed, v.m)
			rows = append(rows, b)
			r -= b
		}
		if fixed && len(rows) != 47 || !fixed && !slices.Equal(rows, []int{340, 266, 207, 162, 126, 99, 77, 60, 47, 36, 20}) {
			t.Fatal(fixed, rows)
		}
	}
	t.Log("fits", ok, "infeasible", no)
}

func TestRoomRepair(t *testing.T) {
	rng := rand.New(rand.NewPCG(602, 42))
	for _, k := range []int{1, 9, 128, 1024, 1536, 1920, 2047, 2048, 2731, 3072} {
		p := roomRepairTable(k)
		for i := range 243 {
			for _, sign := range []int64{-1, 1} {
				z := p.restore(sign * int64(k) * p.lookup[i])
				for j, x := range z {
					if x != int(sign)*k*int(tritTable[i][j]) {
						t.Fatal(k, i, sign, j, x)
					}
				}
			}
		}
		for range 500 {
			var expected [5]int
			var sum int64
			for range k {
				a, c := rng.IntN(3)-1, rng.IntN(243)
				sum += int64(a) * p.lookup[c]
				for j, y := range tritTable[c] {
					expected[j] += a * int(y)
				}
			}
			if got := p.restore(sum); got != expected {
				t.Fatal(k, expected, got)
			}
		}
	}
}
