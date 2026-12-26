//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && !maskstreamprobe && holesprobe && widthprobe && joinprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 17

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackActiveDense(cols, m, k, 16)
	case 2:
		return indexpanel.PackShortMask(cols, m, k, 2)
	case 3:
		return indexpanel.PackHoles(cols, m, k, false)
	case 4, 5, 6:
		return indexpanel.PackTightHoles(cols, m, k, [3]int{24, 18, 17}[variant-4])
	case 7:
		return indexpanel.PackBlockHoles(cols, m, k)
	case 8:
		return indexpanel.PackLookupHoles(cols, m, k)
	case 9, 10, 11, 12, 13, 14:
		kind := [6]indexpanel.JoinLayout{
			indexpanel.Join8, indexpanel.Join16, indexpanel.JoinExpanded, indexpanel.JoinCompact, indexpanel.Join18, indexpanel.JoinShared,
		}[variant-9]
		return indexpanel.PackJoinedHoles(cols, m, k, kind)
	case 15:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
