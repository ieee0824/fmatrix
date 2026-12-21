package main

import "fmt"

// App v30. All of these modes share the exact A and B encodings of
// patch8-combined or patch16-combined. In the -panel variants only the
// result is in panels of consecutive rows of at most eight FP32 values.
var cacheMethods = []string{
	"patch8-nop", "patch8-pld-c", "patch8-pld-ref", "patch8-pld-both", // 61..64
	"patch16-nop", "patch16-pld-c", "patch16-pld-ref", "patch16-pld-both", // 65..68
	"patch8-panel", "patch16-panel", // 69..70
	"patch8-panel-nop", "patch8-panel-pld-c", "patch8-panel-pld-ref", "patch8-panel-pld-both", // 71..74
	"patch16-panel-nop", "patch16-panel-pld-c", "patch16-panel-pld-ref", "patch16-panel-pld-both", // 75..78
	"patch8-panel-scalar", "patch16-panel-scalar", "patch8-panel-vector", "patch16-panel-vector", // 79..82
}

func init() {
	for index, name := range cacheMethods {
		modes[name] = uint32(61 + index)
	}
	benchNames = append(benchNames, cacheMethods...)
}

func patchWidth(mode uint32) int {
	switch {
	case mode == 55 || mode == 56 || mode == 59 || mode == 60 ||
		mode >= 61 && mode <= 64 || mode == 69 || mode >= 71 && mode <= 74 || mode == 79 || mode == 81:
		return 8
	case mode >= 53 && mode <= 82:
		return 16
	}
	return 0
}
func panelResult(mode uint32) bool { return mode >= 69 && mode <= 82 }

// offset is the byte offset in the unpadded panel stream. Fragments can
// span panel boundaries and can begin halfway through the final short row.
// The rolling sum is defined in wire order. Verify it before exposing any
// result to the row-major file writer or reference multiplication.
func putPanels(dst []byte, m, n, offset int, src []byte, sum uint32) (uint32, error) {
	if m <= 0 || n <= 0 || m > 8192 || n > 8192 || len(dst) != m*n*4 ||
		(offset|len(src))&3 != 0 || offset < 0 || offset > len(dst)-len(src) {
		return 0, fmt.Errorf("invalid output panel or byte range")
	}
	for i := offset / 4; len(src) != 0; {
		j := (i / (8 * m)) * 8
		width := min(8, n-j)
		in := i - j*m
		row, q := in/width, in%width
		count := min(width-q, len(src)/4)
		start := (row*n + j + q) * 4
		copy(dst[start:start+4*count], src[:4*count])
		for t := range count {
			sum = sum*31 + word(src, t)
		}
		src = src[count*4:]
		i += count
	}
	return sum, nil
}

// Resident mode has already received the complete (small) reply. Streamed
// mode instead reuses a single <=512 KiB scratch fragment in streamProduct.
func normalizePanels(reply []byte, m, n int) ([]byte, error) {
	if len(reply) != 16+4*m*n || word(reply, 3) < 30 {
		return nil, fmt.Errorf("invalid v30 output header")
	}
	dst := make([]byte, len(reply))
	copy(dst[:16], reply[:16])
	sum, err := putPanels(dst[16:], m, n, 0, reply[16:], 0)
	if err != nil {
		return nil, err
	}
	if sum != word(reply, 2) {
		return nil, fmt.Errorf("panel checksum mismatch")
	}
	return dst, nil
}
