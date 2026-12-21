package main

import (
	"fmt"
	"sort"
)

func roundFour(n int) int { return (n + 3) &^ 3 }

// The last tile can be short. Count each group of four padded rows or
// columns exactly. The 24-byte request header is charged to every tile;
// transport framing, handshakes and retransmissions are separate.
func panelGridCost(m, k, n, h, w int, keep bool) int64 {
	p, q := ceilDiv(m, h), ceilDiv(n, w)
	rows := (p-1)*roundFour(h) + roundFour(m-(p-1)*h)
	cols := (q-1)*roundFour(w) + roundFour(n-(q-1)*w)
	aCopies := q
	if keep {
		aCopies = 1
	}
	return int64(4*((k+1)&^1))*(int64(aCopies)*int64(rows)+int64(p)*int64(cols)) + int64(requestHeader*p*q)
}

func panelSizes(h, k, w int) (int, int) {
	input := requestHeader + 4*((k+1)&^1)*(roundFour(h)+roundFour(w))
	return input, input + 4*h*w
}

// For a fixed h, every w no larger than the widest feasible multiple
// of four is dominated by that multiple: it has at least as many tiles
// and the same or more total B padding. Check the <=3 wider candidates
// and the first few widths tied for the minimum to minimize peak bytes.
func fitPanelGrid(m, k, n, maxRows, maxCols, budget int, keep bool) (int, int, error) {
	bestH, bestW, peak := 0, 0, 0
	var best int64
	limit := min(1<<24, (1<<36)/k)
	for h := 1; h <= maxRows; h++ {
		last := sort.Search(min(maxCols, limit/h), func(i int) bool {
			a, b := panelSizes(h, k, i+1)
			return a > 129<<20 || b > budget
		})
		if last == 0 {
			break
		}
		consider := func(w int) {
			_, used := panelSizes(h, k, w)
			cost := panelGridCost(m, k, n, h, w, keep)
			if bestH == 0 || cost < best || cost == best && used < peak {
				bestH, bestW, best, peak = h, w, cost, used
			}
		}
		aligned := last &^ 3
		if aligned != 0 {
			minWidth := ceilDiv(n, ceilDiv(n, aligned))
			for w := minWidth; w <= roundFour(minWidth); w++ {
				consider(w)
			}
		}
		for w := aligned + 1; w <= last; w++ {
			consider(w)
		}
	}
	if bestH == 0 {
		return 0, 0, fmt.Errorf("tile budget cannot hold one panel4 dot product")
	}
	return bestH, bestW, nil
}
