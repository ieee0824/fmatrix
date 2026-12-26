//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && fewprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 14

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackUnionDense(cols, m, k, 16)
	case 2, 3, 4:
		return indexpanel.PackUnion(cols, m, k, 16, int(variant)+1)
	case 5:
		return indexpanel.PackWindow(cols, m, k, 16, 6)
	case 6:
		return indexpanel.PackFold(cols, m, k, 16, 4, true)
	case 7:
		return indexpanel.PackOffsets(cols, m, k, 16, indexpanel.Rank5)
	case 8:
		return indexpanel.PackUsedRanks(cols, m, k, 16)
	case 9:
		return indexpanel.PackActivePhases(cols, m, k, 16)
	case 10, 11:
		return indexpanel.PackFewPhases(cols, m, k, 16, 1+3*int(variant-10))
	case 12:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
