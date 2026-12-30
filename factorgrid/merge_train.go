package factorgrid

// MergeTrainMode chooses a price for a single common ordered tree.
// Each sample column is evaluated separately, with signs shared in A.
type MergeTrainMode uint8

const (
	// TrainAuto uses the exact price if the check budget covers triple
	// corrections. Otherwise it tries TrainRuns.
	TrainAuto MergeTrainMode = iota
	// TrainExact minimizes nonzero transfers plus binary additions.
	TrainExact
	// TrainBounds separately bounds left and right transfers, with
	// worst-case cost at most 6/5 of the sample optimum.
	TrainBounds
	// TrainLinear minimizes the simpler 6/5 proxy (9U-3C)/5.
	TrainLinear
	// TrainRuns counts the nearest cancellation at each gap, bounds
	// the tail, and minimizes the resulting lower estimate. The price
	// of this tree is also at most 6/5 of the sample optimum.
	TrainRuns
)

// MergeTrainOptions never alters the output of a matrix product.
type MergeTrainOptions struct {
	Mode MergeTrainMode
	// Recheck lets TrainBounds and TrainRuns replay three witnesses
	// per pass and combine exactly priced subtrees. Zero disables
	// this. Limit the number of passes to the active column count.
	Recheck int
	// Static adds this many units per static binary expression, once
	// for the whole sample. Zero optimizes just the dynamic price.
	Static uint32
	// Checks bounds terms, prefix positions, split trials and repeated
	// prefix runs. Zero selects 2^26. See MERGE_TRAIN.md for the formula.
	Checks uint64
	// MaxPositions caps the number of stored sample prefixes, including
	// row origins. Zero selects min(2^22, twoSideLimit).
	MaxPositions int
}

type MergeTrainStats struct {
	Active, Terms, Positions             int
	Mode                                 MergeTrainMode
	Splits, PairRuns, TripleRuns, Checks uint64
	// Corrections is the selected work budget for exact cancellation.
	// Packed is the number of row-sample combinations this budget
	// assigns to bit sets. Only TrainExact uses these sets.
	// TripleRuns counts the old, unshortened tail for comparison.
	Corrections, BinaryExtra, OutlierExtra uint64
	Packed                                 int
	// Rechecks counts completed scans. BestSingle is the least
	// replayed price of any individual witness when Rechecks>0.
	Rechecks               int
	BestSingle             uint64
	Pairs                  int
	Edges, Adds, Cancelled uint64
	// Lower <= optimum <= Price <= Upper. Price is the measured
	// arithmetic and transfer count including the static surcharge.
	Lower, Price, Upper uint64
}

func (s MergeTrainStats) Exact() bool { return s.Lower == s.Price }

// CompileMergeTrain chooses a tree using row-major examples x of size
// d by width. The resulting plan works on every right-hand side.
// Bounds apply only to the sample sum and the stated operation prices.
func CompileMergeTrain(a []int64, m, d int, x []int64, width int, opt MergeTrainOptions) (*MergeFlow, MergeTrainStats, error) {
	if !twoSideShape(m, d) || len(a) != m*d {
		return nil, MergeTrainStats{}, ErrShape
	}
	entries, err := (mergeSource{data: a, leaves: d, outputs: m, step: 1, stride: d}).nonzeros(twoSideLimit)
	if err != nil {
		return nil, MergeTrainStats{}, err
	}
	return compileTrain(entries, m, d, x, width, opt)
}

// CompileMergeTrainSparse uses the same arbitrary-order, distinct,
// nonzero input triples as CompileMergeFlowSparse.
func CompileMergeTrainSparse(terms []MergeTerm, m, d int, x []int64, width int, opt MergeTrainOptions) (*MergeFlow, MergeTrainStats, error) {
	if min(m, d) < 1 || max(m, d, len(terms)) > twoSideLimit {
		return nil, MergeTrainStats{}, ErrShape
	}
	e, err := mergeTerms(terms, m, d, false)
	if err != nil {
		return nil, MergeTrainStats{}, err
	}
	return compileTrain(e, m, d, x, width, opt)
}

// Keep only rows requiring a binary gate. origin maps an active
// coordinate to its actual column in the example matrix.
func trainCore(e []mergeEntry, order, rank []int) (core []mergeEntry, origin []int, rows int) {
	for lo := 0; lo < len(order); {
		hi := lo + 1
		for hi < len(order) && e[order[lo]].out == e[order[hi]].out {
			hi++
		}
		if hi > lo+1 {
			for _, idx := range order[lo:hi] {
				u := e[idx]
				rank[u.leaf] = 1
				u.out = rows
				core = append(core, u)
			}
			rows++
		}
		lo = hi
	}
	for j, v := range rank {
		if v != 0 {
			rank[j] = len(origin)
			origin = append(origin, j)
		}
	}
	for i := range core {
		core[i].leaf = rank[core[i].leaf]
	}
	return core, origin, rows
}

func compileTrain(e []mergeEntry, m, d int, x []int64, width int, opt MergeTrainOptions) (*MergeFlow, MergeTrainStats, error) {
	if width < 1 || width > twoSideLimit || len(x)%width != 0 || len(x)/width != d ||
		opt.Mode > TrainRuns || opt.Recheck < 0 ||
		(opt.Recheck > 0 && opt.Mode != TrainBounds && opt.Mode != TrainRuns) || opt.MaxPositions < 0 || opt.MaxPositions > twoSideLimit {
		return nil, MergeTrainStats{}, ErrShape
	}
	if opt.MaxPositions == 0 {
		opt.MaxPositions = min(1<<22, twoSideLimit)
	}
	if opt.Checks == 0 {
		opt.Checks = 1 << 26
	}
	order, err := mergeEntryOrder(e)
	if err != nil {
		return nil, MergeTrainStats{}, err
	}
	rank := make([]int, d)
	core, orig, rows := trainCore(e, order, rank)
	k, n := len(orig), len(core)+rows
	if k > 0 && k > twoSideLimit/k || n > opt.MaxPositions/width {
		return nil, MergeTrainStats{}, ErrMergeLimit
	}
	s := MergeTrainStats{Mode: opt.Mode, Active: k, Terms: len(core), Positions: n * width}
	h := uint64(k)
	if k >= 2 {
		s.Splits = (h - 1) * h * (h + 1) / 6
	}
	s.Checks = s.Splits + uint64(len(e)) + uint64(s.Positions) + h
	if s.Checks > opt.Checks {
		return nil, MergeTrainStats{}, ErrMergeLimit
	}
	var depth mergeMax
	if k > 0 {
		tab := newTrainSweep(core, orig, rows, x, width, &s)
		s.Checks += s.PairRuns
		if s.Mode == TrainAuto {
			s.Mode = TrainRuns
			if s.Checks+s.Corrections <= opt.Checks {
				s.Mode = TrainExact
			}
		}
		if s.Mode == TrainExact {
			s.Checks += s.Corrections
		}
		if opt.Recheck > 0 {
			// Account for every requested pass, even before an early
			// certificate grants the option to stop. The number of split
			// trials dominates the quadratic table passes for k>=2.
			per := 3*s.Splits + s.PairRuns + 3*uint64(s.Positions) + h
			s.Checks = uint64(len(e)+s.Positions) + uint64(min(k, opt.Recheck))*per
		}
		if s.Checks > opt.Checks {
			return nil, MergeTrainStats{}, ErrMergeLimit
		}
		opt.Mode = s.Mode
		var split []int
		if opt.Recheck > 0 {
			split = tab.stitch(opt, &s)
		} else {
			split, s.Lower, s.Upper = tab.solve(opt, nil)
		}
		depth = splitDepth(k, MergeIntervals, split)
	} else if s.Mode == TrainAuto {
		s.Mode = TrainExact
	}
	p := emitFlow(e, m, d, order, rank, depth, nil)
	if k > 0 {
		p.trainPrice(x, width, &s)
		s.Price = s.Edges + s.Adds + uint64(opt.Static)*uint64(s.Pairs)
		if opt.Recheck > 0 && (s.Price != s.Upper || s.Price > s.BestSingle) {
			panic("train: inconsistent replay")
		}
		if s.Price < s.Lower || s.Price > s.Upper || s.Price > (s.Lower*6)/5 {
			panic("train: inconsistent price")
		}
	}
	return p, s, nil
}
