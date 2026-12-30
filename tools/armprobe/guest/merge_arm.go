//go:build arm && armprobe && !columns && factorprobe && mergeprobe && !layerprobe && !tapeprobe

package main

import "fmatrix/factorgrid"

const layerModes = 24

// Reuse the factor-grid wire format. Include the dense-to-sparse
// conversion for every search which accepts triples.
func compileLayer(id int, a []int64, m, n, w int) (factorProgram, error) {
	if id < 3 {
		modes := [...]factorgrid.MergeMode{factorgrid.MergeBalanced, factorgrid.MergePrefix, factorgrid.MergeIntervals}
		return factorgrid.CompileMerge(a, m, n, factorgrid.MergeOptions{Mode: modes[id]})
	}
	size := 0
	for _, v := range a {
		if v != 0 {
			size++
		}
	}
	terms := make([]factorgrid.MergeTerm, 0, size)
	for j, v := range a {
		if v != 0 {
			terms = append(terms, factorgrid.MergeTerm{Row: j / n, Col: j % n, Value: v})
		}
	}
	if id >= 8 {
		return compileSearchLayer(id, a, m, n, w, terms)
	}
	if id < 5 {
		mode := factorgrid.MergeWaves
		if id == 4 {
			mode = factorgrid.MergeGuarded
		}
		return factorgrid.CompileMergeSparse(terms, m, n, factorgrid.MergeOptions{Mode: mode})
	}
	b := 8
	if id == 5 {
		b = 2
	}
	p, s, err := factorgrid.CompileMergeBand(terms, m, n, b, factorgrid.MergeSearchOptions{ByRows: id == 7})
	if err != nil {
		return nil, err
	}
	if s.Lower > p.Stats().Additions || p.Stats().Additions > s.Upper {
		return nil, factorgrid.ErrShape
	}
	return p, nil
}
