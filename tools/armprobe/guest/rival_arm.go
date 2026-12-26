//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && !offsetprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 14

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackBands(cols, m, k, 16, indexpanel.BandRadius)
	case 1:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 2, 3, 4:
		return indexpanel.PackWindow(cols, m, k, 16, 12-2*int(variant))
	case 5:
		return indexpanel.PackFold(cols, m, k, 16, 0, false)
	case 6, 7:
		return indexpanel.PackZip(cols, m, k, 16, variant == 7)
	case 8, 9, 10:
		return indexpanel.PackFold(cols, m, k, 16, int(variant)-5, false)
	case 11:
		return indexpanel.PackFold(cols, m, k, 16, 4, true)
	case 12:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
