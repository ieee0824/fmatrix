package factorgrid

// Destinations are successive positions in w. Each source precedes
// its destination including direct dependencies inside a stage.
func applyStages[T tapeIndex](groups []tapeStage, refs []T, named, start int, w []int64) int {
	i, j := 0, 0
	for _, g := range groups {
		for ; i < int(g.first); i++ {
			w[start+i] = w[refs[j]] + w[refs[j+1]]
			j += 2
		}
		n := int(g.end) - i
		emitRuns([]tapeRun{{int32(n), g.arity}}, refs[j:], w[start+i:], 1, w)
		j += n * int(g.arity)
		i += n
	}
	for ; i < named; i++ {
		w[start+i] = w[refs[j]] + w[refs[j+1]]
		j += 2
	}
	return j
}

func applyStages4[T tapeIndex](groups []tapeStage, refs []T, named, start int, w []int64) int {
	i, j := 0, 0
	for _, g := range groups {
		for ; i < int(g.first); i++ {
			v := *panelAt(w, int(refs[j]))
			v.plus(panelAt(w, int(refs[j+1])))
			*panelAt(w, start+i) = v
			j += 2
		}
		n := int(g.end) - i
		emitRuns4([]tapeRun{{int32(n), g.arity}}, refs[j:], w[4*(start+i):], 4, w)
		j += n * int(g.arity)
		i += n
	}
	for ; i < named; i++ {
		v := *panelAt(w, int(refs[j]))
		v.plus(panelAt(w, int(refs[j+1])))
		*panelAt(w, start+i) = v
		j += 2
	}
	return j
}
