package factorgrid

// tapeStage represents one run of named sums of the same arity.
// Binary sums before, between and after these stages are implicit.
// Positions count retained sums only, starting with zero.
type tapeStage struct{ first, end, arity int32 }

// MergeStageStats describes a split of the shared definitions in
// construction order into binary sums and contiguous groups. Outputs
// uses RunTape's score as if there were no groups of shared sums.
// Cost includes both optimizations. Expanded and Trials refer only to
// shared groups, excluding output decisions.
type MergeStageStats struct {
	Outputs                                 MergeRunStats
	Price, Groups, Expanded, Trials, Widest int
	Cost                                    int64
}

// StageTape selects equal-arity runs of shared sums as well as outputs.
// Inside a shared group the supporting binary sums must all be computed
// before the first root. Roots may read previous roots in that group.
// At fixed shared order and prices, this minimizes
//
// References + sharedPrice*Groups + outputPrice*Runs
//
// among such partial expansions. The order is the one in the source
// program. Neither addition count changes. Zero maxTerms is unlimited.
// A positive maxTerms limits final arities, retaining binary sums even
// when it equals 1. Time and space are linear in the program length
// plus its input and output dimensions.
func (p *MergeTree) StageTape(maxTerms, sharedPrice, outputPrice int) (*MergeTape, MergeStageStats, error) {
	var z MergeStageStats
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || maxTerms < 0 ||
		sharedPrice < 0 || sharedPrice > linearMax || outputPrice < 0 || outputPrice > linearMax {
		return nil, z, ErrShape
	}
	if maxTerms == 0 {
		maxTerms = linearMax
	}
	a := unpackTape(&p.program)
	runs, s := a.planRuns(maxTerms, outputPrice)
	f := a.families()
	u := f.choose(maxTerms, sharedPrice)
	groups := f.apply(&a, u.groups)
	t := a.runStream(runs, &s, u.expanded)
	q := p.packTape(&a, t, MergeTapeLayout{Mode: MergeStageTape, Runs: len(runs)})
	q.runs, q.groups = runs, groups
	z = MergeStageStats{Outputs: s, Price: sharedPrice, Groups: len(groups), Expanded: u.expanded, Trials: u.trials, Cost: s.Cost - u.score}
	for _, g := range groups {
		z.Widest = max(z.Widest, int(g.arity))
	}
	if z.Cost != int64(len(t.refs))+int64(len(groups))*int64(sharedPrice)+int64(len(runs))*int64(outputPrice) {
		panic("stage price")
	}
	return q, z, nil
}

// A position in the new order is a position in the graph before
// expansion. Removed gates can have forward edges until inlined.
// No such edge remains in the final code stream.
func (f tapeFamilies) apply(a *tapeGraph, g []stageGroup) []tapeStage {
	if len(g) == 0 {
		return nil
	}
	stages := make([]tapeStage, 0, len(g))
	gates := make([]tapeGate, 0, len(a.gates))
	pos := make([]int, len(a.gates))
	base := 1 + a.inputs + len(a.products)
	kept := 0
	emit := func(i int, keep bool) {
		v := a.gates[i]
		v.keep = keep
		pos[i] = base + len(gates)
		gates = append(gates, v)
		if keep {
			kept++
		}
	}
	for i := 0; i < len(f.roots); {
		end, c := i+1, 0
		if len(g) > 0 && g[0].lo == i {
			end, c = g[0].hi, g[0].k-2
			g = g[1:]
		}
		for u := i; u < end; u++ {
			ids := f.private[u]
			for j := len(ids) - 1; j >= 0; j-- {
				emit(ids[j], j >= c)
			}
		}
		if c != 0 {
			stages = append(stages, tapeStage{int32(kept), int32(kept + (end - i)), int32(c + 2)})
		}
		for ; i < end; i++ {
			emit(f.roots[i], true)
		}
	}
	for j, x := range f.owner {
		if x == 0 {
			emit(j, true)
		}
	}
	if len(gates) != len(a.gates) {
		panic("incomplete stage order")
	}
	id := func(x int) int {
		if x < base {
			return x
		}
		return pos[x-base]
	}
	for i := range gates {
		v := &gates[i]
		v.x, v.y = id(v.x), id(v.y)
	}
	for i, x := range a.roots {
		a.roots[i] = id(x)
	}
	a.gates = gates
	return stages
}
