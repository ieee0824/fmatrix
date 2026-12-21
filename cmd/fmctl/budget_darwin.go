package main

import (
	"flag"
	fm "fmatrix"
	"fmt"
	"io"
)

var tileMiB = flag.Int("tile-mib", 0, "choose an output grid by the MiB budget for a request plus its uncompressed result")
var fitEncoded = flag.Bool("tile-packed", false, "size column bands by exact compressed panel costs with -tile-mib and a combined dictionary, adaptive FP32 panels or panel4")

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

type columnBand struct {
	first, width, request int
}

// For fixed row bands and a fixed compressed left dictionary, the right
// side's cost is additive across eight-column panels. The longest fitting
// prefix minimizes the number of requests among whole-panel partitions:
// shifting a boundary right can only reduce the load of the next group.
// Each extra request repeats the same header and left dictionary.
func fitPanels(h, k, n, capCols, budget, left int, sizes []int) ([]columnBand, error) {
	return fitPanelUnits(h, k, n, capCols, budget, left, 8, sizes)
}

func fitPanelUnits(h, k, n, capCols, budget, left, unit int, sizes []int) ([]columnBand, error) {
	if unit < 1 || len(sizes) != ceilDiv(n, unit) || min(h, k, n, capCols, left) <= 0 {
		return nil, fmt.Errorf("invalid column costs")
	}
	limit := min(capCols, (1<<24)/h, (1<<36)/(h*k))
	var cuts []columnBand
	for first, i := 0, 0; first < n; {
		x := columnBand{first: first, request: left}
		for i < len(sizes) {
			if sizes[i] <= 0 {
				return nil, fmt.Errorf("empty encoded panel")
			}
			w := x.width + min(unit, n-unit*i)
			next := x.request + sizes[i]
			if w > limit || next > 129<<20 || next+4*h*w > budget {
				break
			}
			x.width, x.request = w, next
			i++
		}
		if x.width == 0 {
			return nil, fmt.Errorf("cannot fit one panel at column %d, reduce -tile-rows or increase the budget or column limit", first+1)
		}
		cuts = append(cuts, x)
		first += x.width
	}
	return cuts, nil
}

func (codec bandCodec) columns(r io.ReaderAt, a []float32, h, k, n, capCols, budget int) ([]columnBand, error) {
	if !*fitEncoded {
		var bands []columnBand
		for j := 0; j < n; j += capCols {
			bands = append(bands, columnBand{first: j, width: min(capCols, n-j)})
		}
		return bands, nil
	}
	var left int
	unit := 8
	if codec.patch != nil {
		if *format == "patch8" || *format == "patch16" {
			return nil, fmt.Errorf("-tile-packed requires compressed right panels with patch dictionaries")
		}
		left = requestHeader + codec.patch.Bytes()
	} else if codec.quad != nil {
		left = requestHeader + codec.quad.Bytes()
	} else if codec.compact != nil {
		left = requestHeader + 4 + codec.compact.Bytes()
	} else {
		if codec.dict == nil || (*format != "combined" && *format != "row16-combined") {
			return nil, fmt.Errorf("-tile-packed requires a combined dictionary, adaptive FP32 panels or panel4")
		}
		// A single dummy column gives the exact prefix length, including
		// all dictionary tables and padding.
		test := problem{a, make([]float32, k), h, k, 1, *span, *width}
		probe, _, ok := codec.encode(test)
		if !ok {
			return nil, fmt.Errorf("left dictionary does not fit %s", *format)
		}
		left = requestHeader + 4 + int(word(probe, 6))
	}
	var sizes []int
	for j := 0; j < n; j += 256 {
		w := min(256, n-j)
		b, err := readColumns(r, k, n, j, w)
		if err != nil {
			return nil, err
		}
		if codec.quad != nil {
			step, cost, ok := codec.quad.RightPanelBytes(b, w)
			if !ok || j > 0 && unit != step {
				return nil, fmt.Errorf("cannot measure panel4 columns")
			}
			unit = step
			sizes = append(sizes, cost...)
			continue
		}
		if codec.compact != nil {
			sizes = append(sizes, fm.AdaptiveRightPanelBytes(b, k, w)...)
			continue
		}
		var cost []int
		var ok bool
		if codec.patch != nil {
			cost, ok = codec.patch.PiRightPanelBytes(b, w)
		} else {
			cost, ok = codec.dict.PiRightPanelBytes(b, w)
		}
		if !ok {
			return nil, fmt.Errorf("cannot measure right panels")
		}
		sizes = append(sizes, cost...)
	}
	return fitPanelUnits(h, k, n, capCols, budget, left, unit, sizes)
}
