//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && !phaseprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 12

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackWindow(cols, m, k, 16, 6)
	case 2:
		return indexpanel.PackZip(cols, m, k, 16, true)
	case 3:
		return indexpanel.PackOffsets(cols, m, k, 16, indexpanel.Stride5)
	case 4:
		return indexpanel.PackOffsets(cols, m, k, 16, indexpanel.Stride7)
	case 5:
		return indexpanel.PackFold(cols, m, k, 16, 4, true)
	case 6:
		return indexpanel.PackOffsets(cols, m, k, 16, indexpanel.Rank5)
	case 7:
		return indexpanel.PackUsedRanks(cols, m, k, 16)
	case 8, 9:
		return indexpanel.PackArc(cols, m, k, 16, 16+int(variant))
	case 10:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
