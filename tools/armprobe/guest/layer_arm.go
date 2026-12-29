//go:build arm && armprobe && !columns && factorprobe && layerprobe

package main

import "fmatrix/factorgrid"

// A separate build keeps the earlier factor-grid cases reproducible.
// This guest uses the same host framing and both product directions.
const layerModes = 15

func compileLayer(id int, a []int64, m, n, w int) (factorProgram, error) {
	if id == 14 {
		// Ordered inputs have one (k,r,weights...) trailer supplied
		// explicitly. Only this mode may read it.
		at := uintptr(inputAddr + 16 + 8*(m*n+(m+n)*w))
		shape := region[int64](at, 2)
		k, r := shape[0], shape[1]
		if k < 2 || k > 512 || r < 1 || r > 16 || m != n {
			return nil, factorgrid.ErrShape
		}
		p, err := factorgrid.CompileIntersection(int(k), region[int64](at+16, int(r)+1))
		if err != nil || p.Order() != n {
			return nil, factorgrid.ErrShape
		}
		return p, nil
	}
	if id < 9 {
		methods := [...]factorgrid.JohnsonMethod{
			factorgrid.SubsetSums, factorgrid.EdgeDegrees, factorgrid.TwoAnchors,
			factorgrid.ThreeAnchors, factorgrid.ComplementPairs, factorgrid.PrunedPairs,
			factorgrid.SplitPairs, factorgrid.RedirectPairs, factorgrid.DualSums,
		}
		return factorgrid.CompileJohnsonMethod(a, m, n, methods[id])
	}
	methods := [...]factorgrid.JohnsonMethod{
		factorgrid.SubsetSums, factorgrid.DualSums, factorgrid.ComplementPairs,
		factorgrid.PrunedPairs, factorgrid.SplitPairs,
	}
	s, err := factorgrid.RecognizeRadial(a, m, n)
	if err != nil {
		return nil, err
	}
	return s.Compile(methods[id-9])
}
