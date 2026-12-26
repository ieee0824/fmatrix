//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && !maskstreamprobe && holesprobe && !widthprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 12

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackActiveDense(cols, m, k, 16)
	case 2:
		return indexpanel.PackSkips(cols, m, k)
	case 3, 4, 5:
		return indexpanel.PackShortMask(cols, m, k, int(variant)-1)
	case 10:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	case 11:
		return experimentDense(cols, m, k)
	default:
		p, err := indexpanel.PackHoles(cols, m, k, variant%2 == 0)
		if err != nil {
			return nil, err
		}
		if variant >= 8 {
			return p.Digits(), nil
		}
		return p, nil
	}
}
