//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && maskstreamprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 13

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackUnionDense(cols, m, k, 16)
	case 2, 3, 4:
		return indexpanel.PackPivot(cols, m, k, 16, int(variant)+1, indexpanel.Pivot8)
	case 11:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	case 12:
		return experimentDense(cols, m, k)
	default:
		return indexpanel.PackMaskStream(cols, m, k, 16, 3+int(variant-5)%3, variant >= 8)
	}
}
