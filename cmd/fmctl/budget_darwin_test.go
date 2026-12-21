package main

import (
	"bytes"
	matrixinput "fmatrix/internal/fixture"
	"math/rand/v2"
	"testing"
)

func TestFitGridAgainstExhaustive(t *testing.T) {
	rng := rand.New(rand.NewPCG(160, 231))
	for trial := 0; trial < 2500; trial++ {
		m, k, n := 1+rng.IntN(53), 1+rng.IntN(79), 1+rng.IntN(47)
		hmax, wmax := 1+rng.IntN(m), 1+rng.IntN(n)
		budget := 24 + rng.IntN(4*(k*(m+n)+m*n))
		var best int64
		var peak int
		for y := 1; y <= hmax; y++ {
			for x := 1; x <= wmax; x++ {
				used := 24 + 4*(k*(y+x)+x*y)
				if used > budget {
					continue
				}
				// Sum all requests independently, including short edge tiles.
				var cost int64
				for i := 0; i < m; i += y {
					for j := 0; j < n; j += x {
						cost += int64(24 + 4*k*(min(m-i, y)+min(n-j, x)))
					}
				}
				if best == 0 || cost < best || cost == best && used < peak {
					best, peak = cost, used
				}
			}
		}
		h, w, err := fitGrid(m, k, n, hmax, wmax, budget)
		if best == 0 && err != nil {
			continue
		}
		if err != nil || h < 1 || w < 1 || h > hmax || w > wmax || gridCost(m, k, n, h, w) != best ||
			24+4*(k*(h+w)+h*w) != peak {
			t.Fatalf("case %d: %dx%dx%d limits=%dx%d budget=%d got %dx%d %v, want cost=%d peak=%d",
				trial, m, k, n, hmax, wmax, budget, h, w, err, best, peak)
		}
	}
}

func TestEncodedCutsAgainstDP(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 523))
	for trial := 0; trial < 3000; trial++ {
		h, k, n := 1+rng.IntN(300), 1+rng.IntN(50), 1+rng.IntN(200)
		capCols := 1 + rng.IntN(220)
		left := 24 + rng.IntN(1000)
		budget := left + rng.IntN(4*h*n+1)
		costs := make([]int, (n+7)/8)
		for i := range costs {
			costs[i] = 1 + rng.IntN(32*k)
		}
		// Independent dynamic program over all possible previous cuts.
		dp := make([]int, len(costs)+1)
		inf := len(costs) + 1
		for end := 1; end <= len(costs); end++ {
			dp[end] = inf
			req := left
			for start := end - 1; start >= 0; start-- {
				req += costs[start]
				w := min(n, end*8) - start*8
				if w <= capCols && req+4*w*h <= budget {
					dp[end] = min(dp[end], dp[start]+1)
				}
			}
		}
		out, err := fitPanels(h, k, n, capCols, budget, left, costs)
		want := dp[len(costs)]
		if want == inf && err != nil {
			continue
		}
		if err != nil || len(out) != want {
			t.Fatal(trial, h, k, n, capCols, budget, costs, out, err, want)
		}
		first := 0
		for _, cut := range out {
			expected := left
			for _, v := range costs[cut.first/8 : (cut.first+cut.width+7)/8] {
				expected += v
			}
			if cut.first != first || first%8 != 0 || cut.request != expected || cut.request+4*cut.width*h > budget || cut.width > capCols {
				t.Fatal(cut)
			}
			first += cut.width
		}
		if first != n {
			t.Fatal(first, n)
		}
	}
}

func TestEncodedBandSizes(t *testing.T) {
	f, on, mib := *format, *fitEncoded, *tileMiB
	defer func() { *format, *fitEncoded, *tileMiB = f, on, mib }()
	*fitEncoded = true
	*tileMiB = 0
	if _, _, err := tileShape(10, 10, 10, 0, 0); err == nil {
		t.Fatal("missing byte limit")
	}
	*tileMiB = 1
	const m, k, n = 137, 1101, 291
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(13, 101)))
	r := bytes.NewReader(floats(nil, b))
	for _, method := range []string{"combined", "row16-combined", "patch16-combined", "patch8-combined", "patch16-vector", "patch16-pipe", "patch8-scalar", "patch8-vector", "panel4", "panel4-24", "adaptive24", "vector4-w32h128-24"} {
		*format = method
		codec := tileEncoder(a, m, k, method, 29)
		bands, err := codec.columns(r, a, m, k, n, 90, 1<<20)
		if err != nil || len(bands) < 4 {
			t.Fatal(method, bands, err)
		}
		for _, band := range bands {
			side, e := readColumns(r, k, n, band.first, band.width)
			if e != nil {
				t.Fatal(e)
			}
			x := problem{a, side, m, k, band.width, *span, *width}
			raw, choice, ok := x.chooseFor(method, 29)
			actual, _, valid := codec.encode(x)
			if !valid || !bytes.Equal(raw, actual) || !ok || choice != method || len(raw) != band.request {
				t.Fatal(method, band, len(raw), choice, ok)
			}
		}
		if _, err = codec.columns(r, a, m, k, n, 90, 10); err == nil {
			t.Fatal("impossible budget accepted")
		}
	}
	*format = "memory"
	if _, err := tileEncoder(a, m, k, *format, 27).columns(r, a, m, k, n, 90, 1<<20); err == nil {
		t.Fatal("unfixed dictionary")
	}
}

func TestBudgetLimits(t *testing.T) {
	old := *tileMiB
	defer func() { *tileMiB = old }()
	for _, invalid := range []int{-1, 194} {
		*tileMiB = invalid
		if _, _, err := tileShape(10, 10, 10, 0, 0); err == nil {
			t.Fatal(invalid)
		}
	}
	for _, dims := range [][3]int{{8192, 8192, 8192}, {8192, 1, 8192}, {1, 8192, 8192}, {8192, 8192, 1}, {5678, 2345, 5678}} {
		m, k, n := dims[0], dims[1], dims[2]
		var prev int64
		for limit := 1; limit <= 193; limit++ {
			*tileMiB = limit
			h, w, err := tileShape(m, k, n, 0, 0)
			used := 4*k*(h+w) + 24
			if err != nil || min(h, w) < 1 || h > m || w > n || used+4*h*w > limit<<20 ||
				used > 129<<20 || h*k*w > 1<<36 || h*w > 1<<24 {
				t.Fatal(dims, limit, h, w, err)
			}
			cost := gridCost(m, k, n, h, w)
			if prev > 0 && cost > prev {
				t.Fatal("more memory increased traffic", cost, prev)
			}
			prev = cost
		}
	}
	*tileMiB = 145
	if h, w, err := tileShape(8192, 8192, 8192, 0, 0); err != nil || h != 2048 || w != 2048 ||
		gridCost(8192, 8192, 8192, h, w) != 1<<31+16*24 {
		t.Fatal(h, w, err)
	}
}
