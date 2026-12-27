//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && !tripleprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 8

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackQuotaLocal(cols, m, k, 16)
	case 1:
		return indexpanel.PackFragments(cols, m, k, 16, 4)
	case 2, 3, 4:
		return indexpanel.PackIntervals(cols, m, k, 16, indexpanel.IntervalMode(variant-2))
	case 5:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 6:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
