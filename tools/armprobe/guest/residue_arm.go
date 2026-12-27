//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && intervalprobe && experimentprobe && shapeprobe && tripleprobe && windowprobe && rivalprobe && offsetprobe && usedprobe && phaseprobe && unionprobe && pivotprobe && !maskstreamprobe && !holesprobe && quickprobe && repairprobe

package main

import "fmatrix/internal/indexpanel"

const experimentMethods = 14

func experimentPlan(cols []byte, m, k int, variant uint32) (indexpanel.Product, error) {
	switch variant {
	case 0:
		return indexpanel.PackShapes(cols, m, k, 16)
	case 1:
		return indexpanel.PackActiveDense(cols, m, k, 16)
	case 2:
		return indexpanel.PackDegree16(cols, m, k, 3)
	case 12:
		return indexpanel.DirectPositions16(cols, m, k, 16)
	case 13:
		return experimentDense(cols, m, k)
	default:
		o := indexpanel.RepairOptions{
			Groups: 3, Windows: 8, RowsPerWindow: 64, MaxExceptions: m / 4,
			Rewrite:  variant == 3 || variant == 6,
			Compact:  variant == 5 || variant == 8 || variant == 11,
			Residual: variant >= 9,
		}
		p, ok := indexpanel.TryRepairProjection(cols, m, k, 16, o)
		if !ok {
			return indexpanel.PackDegree16(cols, m, k, 3)
		}
		if variant >= 6 && variant != 9 {
			return p.Accelerated(), nil
		}
		return p, nil
	}
}
