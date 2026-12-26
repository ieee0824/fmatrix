//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && !windowprobe && splitprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 10

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackQuotaLocal(cols, m, k, 16)
	case 1:
		return indexpanel.PackCircle(cols, m, k, 16, false)
	case 2:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 3, 4:
		return indexpanel.PackTriples(cols, m, k, 16, 11-int(variant))
	case 5, 6, 7:
		return indexpanel.PackSeven(cols, m, k, 16, variant != 6, variant != 5)
	case 8:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
