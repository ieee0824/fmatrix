package coindex

// WarmRule delays the same two-witness construction until enough
// completed scans have accumulated. The direct query ordering is fixed.
type WarmRule uint8

const (
	WarmPlain WarmRule = iota
	WarmTwo
	WarmAll32
	WarmTop32
	WarmAll64
	WarmTop64
	WarmMean32
	WarmMean64
)

type WarmStats struct {
	ParentStats
	Built, Extensions int
}

// fence holds the largest b past scan lengths in ascending order, with
// implicit zero-length scans until b requests have arrived. At any time
// ends[0] is the number of rows with at least b past visits.
type fence struct {
	ends [64]int
}

func (f *fence) observe(n, b int) {
	if n <= f.ends[0] {
		return
	}
	j := 0
	for j+1 < b && f.ends[j+1] < n {
		f.ends[j] = f.ends[j+1]
		j++
	}
	f.ends[j] = n
}

type warmSearch struct {
	witnessSearch
	barrier    fence
	last       *lastByColumn
	stamp      []int
	extensions int
}

func (s *warmSearch) extend(end int) {
	if end <= len(s.parents) {
		return
	}
	if s.last == nil {
		s.last = new(lastByColumn)
		s.stamp = make([]int, s.m)
		s.parents = make([]uint32, 0, s.m)
	}
	from := len(s.parents)
	s.parents = s.parents[:end]
	if from == 0 {
		s.parents[0] = uint32(s.full) * 0x10001
	}
	s.extendLast(true, from, s.last, s.stamp)
	s.extensions++
}

func (s *warmSearch) exploreWarm(rule WarmRule) {
	s.small()
	if rule <= WarmTwo {
		if rule == WarmTwo {
			s.buildParents(ParentTwo)
			if len(s.parents) > 0 {
				s.extensions++
			}
		}
		s.walk(nil, s.directWords)
		return
	}
	b := 32
	if rule == WarmAll64 || rule == WarmTop64 || rule == WarmMean64 {
		b = 64
	}
	all := rule == WarmAll32 || rule == WarmAll64
	price := uint64(b) * uint64(s.m)
	s.walk(nil, func(part int) {
		if len(s.parents) == s.m {
			s.directWords(part)
			return
		}
		if all {
			if s.log.RawRows >= price {
				s.extend(s.m)
			}
			s.directWords(part)
			return
		}
		limit := s.barrier.ends[0]
		if rule == WarmMean32 || rule == WarmMean64 {
			limit = s.barrier.mean(b)
		}
		s.extend(limit)
		before := s.log.RawRows
		s.directWords(part)
		s.barrier.observe(int(s.log.RawRows-before), b)
	})
}

// SolveWarm preserves all projected supports and the exact global plan.
// A paid prefix changes only the work done to count a projection.
func SolveWarm(rows []byte, n int, obj Objective, rule WarmRule) (WidePlan, WarmStats, bool) {
	var s warmSearch
	if rule > WarmMean64 || !s.start(rows, n, 16, obj) {
		return WidePlan{}, WarmStats{}, false
	}
	s.exploreWarm(rule)
	plan, st, ok := s.partition()
	return plan, WarmStats{ParentStats{st, s.candidates, s.hashed}, len(s.parents), s.extensions}, ok
}

// Use a common distribution on trigger counts for all rows. The expected
// prefix is a weighted sum of descending order statistics. Rounding the
// CDF upward only adds to the prefix. Sum whole and fractional bits
// separately so input sizes above 2^32 are also valid on a 64-bit host.
func (f *fence) mean(b int) int {
	weights := weights32[:]
	if b == 64 {
		weights = weights64[:]
	}
	var whole, frac uint64
	for j, w := range weights {
		x := uint64(f.ends[b-1-j])
		whole += (x >> 32) * uint64(w)
		frac += uint64(uint32(x)) * uint64(w)
	}
	return int(whole + ((frac + 0xffffffff) >> 32))
}

// CDF[j] = ceil(2^32 * ((1+1/b)^j-1) / ((1+1/b)^b-1)).
// The differences sum to 2^32. TestWarmWeights checks exact arithmetic.
var weights32 = [...]uint32{
	80034895, 82535985, 85115234, 87775086, 90518057, 93346746, 96263832, 99272077,
	102374329, 105573527, 108872700, 112274971, 115783565, 119401800, 123133107, 126981017,
	130949173, 135041336, 139261376, 143613295, 148101211, 152729373, 157502166, 162424109,
	167499862, 172734232, 178132178, 183698808, 189439396, 195359377, 201464358, 207760118,
}

var weights64 = [...]uint32{
	39537552, 40155326, 40782753, 41419984, 42067171, 42724470, 43392040, 44070041,
	44758635, 45457989, 46168270, 46889649, 47622300, 48366398, 49122124, 49889656,
	50669183, 51460888, 52264965, 53081605, 53911005, 54753364, 55608886, 56477774,
	57360240, 58256493, 59166752, 60091231, 61030157, 61983754, 62952249, 63935879,
	64934876, 65949484, 66979945, 68026506, 69089421, 70168942, 71265333, 72378853,
	73509773, 74658363, 75824900, 77009664, 78212940, 79435017, 80676189, 81936755,
	83217016, 84517283, 85837865, 87179081, 88541255, 89924712, 91329785, 92756814,
	94206138, 95678110, 97173080, 98691409, 100233463, 101799610, 103390230, 105005701,
}
