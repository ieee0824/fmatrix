package factorgrid

// MergeRotationOptions selects a seed and a bounded search along
// both child spines at every branch. Reach and Passes default to
// one. Reach is clipped at Active-2. Seed may be MergeBalanced,
// MergePrefix or MergeGuarded.
type MergeRotationOptions struct {
	MergeSearchOptions
	Seed          MergeMode
	Reach, Passes int
}

// Counts are for the requested direction of Mul. Gaps, Moves and
// States accumulate across all completed passes. A move opens one
// branch. States counts only grids with a nonempty crossing.
type MergeRotationStats struct {
	Active, Reach, Passes int
	Initial, Final        int
	Gaps, Moves, States   uint64
}

// CompileMergeRotations improves an ordered merge tree, then emits
// an exact program for the original sparse matrix. More passes cannot
// increase additions. More reach may change earlier decisions.
//
// For k active leaves, s entries, h=1+effective reach and p requested
// passes, Checks charges m+n+s plus p*(k+core entries)*h before early
// exit. Given D seed additions in the construction direction, time is
// O(m+n+s+p*(s+(D+k)*h)) with a balanced or prefix seed. A guarded
// seed adds O((s+k) log(k+1)). Space O(m+n+s*h+h*h) words.
func CompileMergeRotations(terms []MergeTerm, m, n int, opt MergeRotationOptions) (*MergeTree, MergeRotationStats, error) {
	var z MergeRotationStats
	if opt.Reach < 0 || opt.Passes < 0 || (opt.Seed != MergeBalanced && opt.Seed != MergePrefix && opt.Seed != MergeGuarded) {
		return nil, z, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt.MergeSearchOptions)
	if err != nil {
		return nil, z, err
	}
	if s.k < 2 {
		p, e := s.build(mergeMax{})
		if e != nil {
			return nil, z, e
		}
		z.Initial, z.Final = p.changeInAdds(), p.changeInAdds()
		return p, z, nil
	}
	var seed []int
	if opt.Seed == MergeGuarded {
		_, g := mergeGuards(s.k, s.r, s.core)
		seed, _ = guardOrder(s.k, g)
	} else {
		seed = splitDepth(s.k, opt.Seed, nil).values
	}
	return s.rotate(seed, opt.Reach, opt.Passes)
}

func (s *mergeSearch) rotate(seed []int, reach, passes int) (*MergeTree, MergeRotationStats, error) {
	var z MergeRotationStats
	t, p := min(s.k-2, max(1, reach)), max(1, passes)
	h := uint64(t + 1)
	if uint64(s.k+len(s.core)) > s.room/h/uint64(p) || h*h > uint64(linearMax) ||
		uint64(len(s.core)) > uint64(linearMax-1)/(2*h) {
		return nil, z, ErrMergeLimit
	}
	order, err := mergeEntryOrder(s.core)
	if err != nil {
		return nil, z, err
	}
	tree := newRotationTree(seed)
	z.Active, z.Reach = s.k, t
	for i := 0; i < p; i++ {
		v := tree.improve(s.core, order, t, nil)
		if i == 0 {
			z.Initial = v.before
		}
		z.Gaps += uint64(v.gaps)
		z.Moves += v.moves
		z.States += v.states
		z.Final = v.adds
		z.Passes++
		if v.before == v.adds {
			break
		}
	}
	_, depth := tree.schedule()
	plan, err := s.build(depth)
	if err != nil {
		return nil, z, err
	}
	delta := plan.changeInAdds()
	z.Initial += delta
	z.Final += delta
	return plan, z, nil
}
