//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && !maskstreamprobe && !holesprobe && quickprobe && !repairprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 11

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackActiveDense(cols, m, k, 16)
	case 2:
		return indexpanel.PackDegree16(cols, m, k, 3)
	case 9:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	case 10:
		return experimentDense(cols, m, k)
	default:
		// No multiprecision fallback in this bare-metal footprint.
		g := 3 + (int(variant)-3)/2
		if variant >= 7 {
			g = int(variant) - 4
		}
		p, ok := indexpanel.TrySmallProjection(cols, m, k, 16, g, variant%2 == 0 || variant >= 7)
		if !ok {
			return nil, indexpanel.ErrShape
		}
		if variant >= 7 {
			return p.Paired(), nil
		}
		return p, nil
	}
}
