package rankpack

import (
	"slices"
	"testing"
)

func chainExample(t *testing.T, d []uint32, law ChainLaw, g int) {
	t.Helper()
	k, b := len(d)+1, law.Rank
	var points []uint32
	x, s := uint32(0), 0
	for i := 1; i <= g; i++ {
		for j := 0; j < k; j++ {
			points = append(points, x)
			x++
		}
		if i == g {
			extra := uint32(law.Holes)
			for j := s; j < b; j++ {
				extra = min(extra, d[j]-uint32(j))
			}
			for j := 0; j < k+s; j++ {
				if j == s+1 {
					x += extra
				}
				points = append(points, x)
				x++
			}
		} else {
			for r := 0; r < (k+s)/b; r++ {
				for j := 0; j < b; j++ {
					points = append(points, x)
					x++
				}
				x += uint32(law.Holes)
			}
			s = (s + k) % b
		}
	}
	if len(points) != 2*k*g || !slices.IsSorted(points) || consecutive(points, d) != g || len(PackDistances(points, d)) != 2*g ||
		law.At(uint64(x)) != uint64(g) || law.At(uint64(x-1)) != uint64(g-1) {
		t.Fatalf("invalid example k=%d d=%v law=%v g=%d count=%d", k, d, law, g, x)
	}
}

func TestGapArbitraryPeriod(t *testing.T) {
	for p := 1; p <= 63; p++ {
		k := 2*p + 1
		d := make([]uint32, k-1)
		for j := 1; j < k; j++ {
			d[j-1] = uint32(j)
			if j > p {
				d[j-1] = uint32(j + p + (j+p-1)/p)
			}
		}
		law, ok := ChainGap(d)
		if !ok || law.Rank != p || law.Holes != 1 || len(law.Rises) != p || law.Period != uint64(k*k) {
			t.Fatal(p, law, d)
		}
		for _, g := range []int{1, p, p + 1, 2*p + 1} {
			chainExample(t, d, law, g)
			n := uint64(2*k*g + 2*(g-1) + (g+p-1)/p)
			if law.At(n) != uint64(g) || law.At(n-1) != uint64(g-1) {
				t.Fatal(d, g, n)
			}
		}
	}
}

func TestGapChainFive(t *testing.T) {
	for _, d := range [][]uint32{{1, 2, 6, 8, 10, 15}, {1, 2, 8, 10, 12, 15}, {1, 2, 3, 9, 10, 11}, {3, 7, 15}, {1, 255}} {
		c, ok := ChainGap(d)
		if !ok {
			t.Fatalf("not proved %v", d)
		}
		t.Log(d, c)
		for g := 1; g <= 15; g++ {
			chainExample(t, d, c, g)
		}
	}
}

func TestGapChainProfiles(t *testing.T) {
	num, extra := 0, 0
	for k := 2; k <= 7; k++ {
		d := make([]uint32, k-1)
		var enumerate func(int, uint32)
		enumerate = func(i int, first uint32) {
			if i < len(d) {
				for v := max(first, uint32(i+1)); v <= 15; v++ {
					d[i] = v
					enumerate(i+1, v)
				}
				return
			}
			if law, yes := ChainGap(d); yes {
				num++
				if _, ok := ConsecutiveGapPeriods(d, 4095); !ok {
					extra++
				}
				chainExample(t, d, law, 2*len(law.Rises)+1)
			}
		}
		enumerate(0, 1)
	}
	t.Logf("%d chain profiles, %d additional", num, extra)
}
