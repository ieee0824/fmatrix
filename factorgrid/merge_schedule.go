package factorgrid

// MergeScheduleOptions optionally allows improvements across the
// initial group boundaries. Leave Reach and Passes both zero to
// preserve the hierarchy. Otherwise the defaults and resource charges
// are those of CompileMergeRotations after the costs of the hierarchy.
type MergeScheduleOptions struct {
	MergeSearchOptions
	Reach, Passes int
}

// MergeScheduleStats describes the original hierarchy and any
// improvement. Rotation.Initial and Rotation.Final count additions
// in the direction of Mul, including with no rotations.
type MergeScheduleStats struct {
	MergeTierStats
	Rotation MergeRotationStats
}

func scheduleLevels(d int, widths []int, room uint64) (tierLayout, error) {
	if d < 2 && len(widths) == 0 {
		return tierLayout{width: d, bound: 1}, nil
	}
	if len(widths) == 0 || widths[0] < 2 {
		return tierLayout{}, ErrShape
	}
	t, e := planLevels(d, widths[0], room, func(_ int, i int) int {
		if i >= len(widths) {
			return 0
		}
		return widths[i]
	})
	if e != nil {
		return tierLayout{}, e
	}
	if len(t.levels) != len(widths) {
		return tierLayout{}, ErrShape
	}
	return t, nil
}

// CompileMergeSchedule optimizes each group of an explicit sequence
// of widths, bottom to top. Stop as soon as one group remains, or use
// an empty slice with no active positions. Widths must be >=2 and are
// clipped to the remaining child count. Widths are not retained.
func CompileMergeSchedule(terms []MergeTerm, m, n int, widths []int, opt MergeScheduleOptions) (*MergeTree, MergeScheduleStats, error) {
	var z MergeScheduleStats
	if opt.Reach < 0 || opt.Passes < 0 {
		return nil, z, ErrShape
	}
	s, e := prepareMergeSearch(terms, m, n, opt.MergeSearchOptions)
	if e != nil {
		return nil, z, e
	}
	t, e := scheduleLevels(s.k, widths, s.room)
	if e != nil {
		return nil, z, e
	}
	return s.schedule(t, opt.Reach, opt.Passes)
}

func (s *mergeSearch) schedule(t tierLayout, reach, passes int) (*MergeTree, MergeScheduleStats, error) {
	priority, seed := s.tierOrder(t)
	if s.k < 2 || reach == 0 && passes == 0 {
		p, _, e := s.finishTiers(priority, seed)
		if e != nil {
			return nil, MergeScheduleStats{}, e
		}
		cost := p.Stats().Additions
		r := MergeRotationStats{Active: s.k, Initial: cost, Final: cost}
		return p, MergeScheduleStats{seed, r}, nil
	}
	s.room -= t.splits
	p, r, e := s.rotate(priority, reach, passes)
	if e != nil {
		return nil, MergeScheduleStats{}, e
	}
	return p, MergeScheduleStats{seed, r}, nil
}
