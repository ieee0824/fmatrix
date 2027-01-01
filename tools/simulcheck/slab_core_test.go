package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestSlabCarries(t *testing.T) {
	for u := 0; u < 64; u++ {
		g := guardSlab(u)
		if g.force() {
			t.Fatal(u)
		}
		for i := 0; i < 1<<18; i++ {
			x, y, z := (i&63)-32, ((i>>6)&63)-32, (i>>12)-32
			want := u+max(oddAbs(x), oddAbs(y), oddAbs(z)) >= 64
			if g.outside(int32(i)) != want || g.outside(int32(i-(1<<18))) != want {
				t.Fatal(u, i, x, y, z, want)
			}
		}
	}
	if !guardSlab(64).force() {
		t.Fatal("precision")
	}
}

func TestSlabSum(t *testing.T) {
	g := rand.New(rand.NewPCG(776, 243))
	for blocks := 1; blocks <= 64; blocks++ {
		for trial := range 2000 {
			var want [4]int
			var sum, even int32
			for b := range blocks {
				v := int32(g.IntN(1<<25) - (1 << 24))
				if trial%4 == 1 {
					v = -1
				}
				if trial%4 == 2 {
					v = 1<<24 - 1
				}
				if trial%4 == 3 {
					v = -1<<24 + int32(b)
				}
				sum += v
				even += v & slabEven
				for i, x := range slabRead(v) {
					want[i] += x
				}
			}
			if got := slabFinish(sum, even, blocks); got != want {
				t.Fatal(blocks, got, want)
			}
		}
	}
}

// Independent left row and right columns. On fixing the support
// size of the row, all three trit sums use independent columns.
func slabExpected(k, width int) (scans, alerts, forced, dots, items float64) {
	logMiss := 0.
	for i := 0; i < k; i += width {
		n := min(width, k-i)
		tail, p, _ := quartetTails(n, 64)
		u := make([]float64, n+1)
		u[0] = 1
		for l := 1; l <= n; l++ {
			for j := l; j >= 1; j-- {
				u[j] = (u[j] + 2*u[j-1]) / 3
			}
			u[0] /= 3
		}
		prob, all := 0., 0.
		if n == 64 {
			all = u[64]
		}
		for j, v := range tail {
			prob += u[j] * v * (3 - v*(3-v))
		}
		logMiss += math.Log1p(-prob)
		alerts += prob
		forced += all
		dots += 3*p + all
		items += float64(n) * (3*p + all)
	}
	scans = -math.Expm1(logMiss)
	return
}

func TestSlabPrediction(t *testing.T) {
	const rows = 1536 * 384
	for _, k := range []int{512, 768, 1024, 1152} {
		for _, width := range []int{64, 56, 48, 32} {
			scans, alerts, all, dots, items := slabExpected(k, width)
			columns := 384 * (1 + items/float64(k))
			if scans > 1 || scans > alerts+1e-14 || alerts+3*all > dots+1e-14 || columns > 386.276 {
				t.Fatal(k, width, scans, alerts, all, dots, columns)
			}
			if k == 1024 && width == 64 && math.Abs(dots*rows-55921.139756) > 1e-5 {
				t.Fatal(dots)
			}
			t.Logf("K %d width %d scanned %.9g alerted %.9g unsafe %.9g dots %.9g columns %.9f", k, width, scans*rows, alerts*rows, all*rows, dots*rows, columns)
		}
	}
}
