//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && !maskstreamprobe && holesprobe && widthprobe && !joinprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 18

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
	case 4, 5, 6, 7:
		return indexpanel.PackTightHoles(cols, m, k, [4]int{24, 20, 19, 18}[variant-4])
	case 8, 9:
		return indexpanel.PackSmallHoles(cols, m, k, variant == 9)
	case 10, 11:
		p, err := indexpanel.PackTightHoles(cols, m, k, 17)
		if variant == 10 && err == nil {
			return p.OrbitPortable(), nil
		}
		return p, err
	case 12, 13:
		return indexpanel.PackScaledHoles(cols, m, k, variant == 13)
	case 14:
		return indexpanel.PackBlockHoles(cols, m, k)
	case 15:
		return indexpanel.PackLookupHoles(cols, m, k)
	case 16:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	default:
		return experimentDense(cols, m, k)
	}
}
