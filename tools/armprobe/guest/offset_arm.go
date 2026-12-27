//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && !usedprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 15

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackWindow(cols, m, k, 16, 6)
	case 2:
		return indexpanel.PackZip(cols, m, k, 16, true)
	case 3:
		return indexpanel.PackFold(cols, m, k, 16, 0, false)
	case 4, 5, 6:
		return indexpanel.PackFold(cols, m, k, 16, int(variant)-1, false)
	case 7:
		return indexpanel.PackFold(cols, m, k, 16, 4, true)
	case 8, 9, 10, 11, 12:
		return indexpanel.PackOffsets(cols, m, k, 16, indexpanel.OffsetMode(variant-8))
	case 13:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
