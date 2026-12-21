package main

import (
	"flag"
	"fmt"
)

var tileMiB = flag.Int("tile-mib", 0, "choose an output grid by the MiB budget for a request plus its uncompressed result")

const requestHeader = 24

func ceilDiv(a, b int) int { return (a + b - 1) / b }

// The device holds A[h,k], B[k,w] and C[h,w] together. For a grid with
// p row bands and q column bands, each A row is sent q times and each B
// column p times. This formula counts edge tiles exactly, including the
// request header. It excludes the separate USB framing and result data.
func gridCost(m, k, n, h, w int) int64 {
	p, q := int64(ceilDiv(m, h)), int64(ceilDiv(n, w))
	return 4*int64(k)*(int64(m)*q+int64(n)*p) + requestHeader*p*q
}

// Inputs to this function have already passed the dimension checks.
// For each possible h only the widest feasible w needs to be considered:
// increasing w never increases gridCost. Shrink equal-cost bands to
// balance edge tiles and reduce peak size. O(m) time, O(1) extra space.
func fitGrid(m, k, n, maxRows, maxCols, budget int) (int, int, error) {
	limit := min(1<<24, (1<<36)/k)
	room := (budget - requestHeader) / 4
	req := ((129 << 20) - requestHeader) / 4
	bestH, bestW, peak := 0, 0, 0
	var best int64
	for h := 1; h <= maxRows; h++ {
		w := min(maxCols, limit/h, req/k-h, (room-k*h)/(k+h))
		if w < 1 {
			break
		}
		p, q := ceilDiv(m, h), ceilDiv(n, w)
		y, x := ceilDiv(m, p), ceilDiv(n, q)
		cost := gridCost(m, k, n, y, x)
		used := k*(y+x) + y*x
		if bestH == 0 || cost < best || cost == best && used < peak {
			bestH, bestW, best, peak = y, x, cost, used
		}
	}
	if bestH == 0 {
		return 0, 0, fmt.Errorf("tile budget cannot hold one dot product")
	}
	return bestH, bestW, nil
}
