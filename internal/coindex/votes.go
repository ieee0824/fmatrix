package coindex

// VoteMode specifies how many exterior bits of a contiguous interval may
// be predicted, and how much to charge per exact single-bit correction.
type VoteMode byte

const (
	VotesPrice VoteMode = iota
	VotesSingle
	VotesFlat4
	VotesRight4
	VotesLeft4
	VotesBoth4
	VotesLower
	VotesUpper
)

// Predicted bits come from the right for a positive Tail and from the
// left for a negative Tail. Q counts only the unpredicted core.
type VotePart struct {
	Interval
	Tail, Errors int
}

type VotePlan struct {
	Parts              [MaxGroups]VotePart
	Count, Fee, Errors int
}

func (mode VoteMode) penalty() int {
	if mode == VotesLower {
		return 12
	}
	if mode == VotesUpper {
		return 48
	}
	return 24
}

// A triangular table of best edges. All charges for an error are even
// and the per-key charge is odd. Thus the low bit of the fee reveals the
// parity of Q. Store (Q-1)/2 in 7 bits, tail preference in 4, fee in 21.
// The fee excluding the row scan is at most 193*256 + 48*4*8192 < 2^21.
type voteEdges [128 * 129 / 2]uint32

func voteIndex(start, end int) int { return (end*(end-1))/2 + start }
func (edges *voteEdges) offer(start, end, q, penalty, limit int, reverse bool, errors *[4]int) {
	charge := 0
	for tail := 0; tail <= limit; tail++ {
		a, b, tag := start, end+tail, 2*tail
		if reverse {
			a, b = start-tail, end
		} else if tail != 0 {
			tag--
		}
		if tail > 0 {
			charge += penalty * errors[tail-1]
		}
		cost := charge + (12*((b-a+7)/8)+1)*q
		value := uint32(cost)<<11 | uint32(tag)<<7 | uint32((q-1)/2)
		i := voteIndex(a, b)
		if edges[i] == 0 || value < edges[i] {
			edges[i] = value
		}
	}
}

func voteDecode(start, end, penalty int, v uint32) VotePart {
	tag := int(v>>7) & 15
	d := -(tag / 2)
	if tag%2 != 0 {
		d = (tag + 1) / 2
	}
	fee := int(v >> 11)
	q := 2*(int(v&127)+1) - (fee & 1)
	errors := (fee - (12*((end-start+7)/8)+1)*q) / penalty
	return VotePart{Interval{start, end, q}, d, errors}
}

func (edges *voteEdges) solve(n, m, penalty int) VotePlan {
	// dp[g,j]: best cost to cover the first j bits with exactly g groups.
	// Ties are resolved by smaller final start, then recursively.
	const inf = 1 << 30
	var cut [MaxGroups + 1][129]byte
	var prev, next [129]int
	for j := 1; j <= n; j++ {
		prev[j] = inf
	}
	plan := VotePlan{Fee: inf}
	for g := 1; g <= min(n, MaxGroups); g++ {
		for j := g; j <= n; j++ {
			best := inf
			for i := g - 1; i < j; i++ {
				v := edges[voteIndex(i, j)]
				if v != 0 {
					fee := prev[i] + 6*m + int(v>>11)
					if fee < best {
						best = fee
						cut[g][j] = byte(i)
					}
				}
			}
			next[j] = best
		}
		if next[n] < plan.Fee {
			plan.Fee, plan.Count = next[n], g
		}
		if (g+1)*6*m >= plan.Fee {
			break
		}
		prev = next
	}
	for g := plan.Count; g > 0; g-- {
		start := int(cut[g][n])
		part := voteDecode(start, n, penalty, edges[voteIndex(start, n)])
		plan.Parts[g-1] = part
		plan.Errors += part.Errors
		n = start
	}
	return plan
}

func voteAbs(v int16) int {
	if v < 0 {
		return -int(v)
	}
	return int(v)
}

type voteTally struct {
	// Balance is ones minus zeros for each class and predicted bit.
	// Count signed partial sums in [-16384,16384].
	balance     [256][4]int16
	first, last [256]byte
	head        [129]uint16
	next        [256]uint16
}

func (v *voteTally) tally(s *suffixIndex, packed []byte, m int, cur byte, tail []byte, flat bool) (errors [4]int) {
	if len(tail) == 0 {
		return
	}
	old := packed[int(cur/8)*m:]
	var following [4][]byte
	for d, x := range tail {
		following[d] = packed[int(x/8)*m:]
	}
	size := s.classes
	if flat {
		size = 1
	}
	clear(v.balance[:size])
	for i, rank := range s.rank {
		key := byte(0)
		if !flat {
			key = s.remap[2*int(rank)+int(old[i]>>(cur&7)&1)]
		}
		delta := &v.balance[key]
		for d, x := range tail {
			bit := (following[d][i] >> (x & 7)) & 1
			delta[d] += 2*int16(bit) - 1
		}
	}
	for d := range tail {
		total := m
		for i := range size {
			total -= voteAbs(v.balance[i][d])
		}
		errors[d] = total / 2
	}
	if !flat {
		clear(v.head[:s.width+1])
		for j := range s.classes {
			v.first[j], v.last[j] = byte(j), byte(j)
			// The boundary after these classes merge no longer separates
			// two suffixes of length gap or shorter. Zero is never needed.
			if gap := s.gap[j]; j > 0 && gap > 0 {
				v.next[j] = v.head[gap]
				v.head[gap] = uint16(j)
			}
		}
	}
	return
}

// At a fixed boundary j the left run ends at j-1 and the right one
// starts at j, even when several boundaries have the same gap. Link the
// outer endpoints in O(1). No per-row relabelling is needed on merges.
func (v *voteTally) merge(width, limit int, errors *[4]int) {
	for j := v.head[width]; j != 0; j = v.next[j] {
		l, r := v.first[j-1], v.last[j]
		v.first[r], v.last[l] = l, r
		for d := range limit {
			a, b := v.balance[l][d], v.balance[j][d]
			errors[d] += (voteAbs(a) + voteAbs(b) - voteAbs(a+b)) / 2
			v.balance[l][d] = a + b
		}
	}
}

func (edges *voteEdges) scan(packed, rank, ids []byte, mode VoteMode, reverse bool) {
	m, n := len(rank), len(ids)
	var support [129]uint16
	var tally voteTally
	s := suffixIndex{rank: rank, classes: 1}
	// A fresh remap is zero everywhere, including on the reverse sweep.
	prev := ids[0]
	depth := 4
	if mode == VotesSingle {
		depth = 1
	}
	if mode == VotesPrice {
		depth = 0
	}
	for i, cur := range ids {
		s.extend(packed[int(prev/8)*m:], packed[int(cur/8)*m:], prev&7, cur&7, &support)
		prev = cur
		end := i + 1
		tail := ids[end:min(n, end+depth)]
		errors := tally.tally(&s, packed, m, cur, tail, mode == VotesFlat4)
		for width := s.width; width >= 1; width-- {
			if len(tail) != 0 && mode != VotesFlat4 {
				tally.merge(width, len(tail), &errors)
			}
			a, b := end-width, end
			if reverse {
				a, b = n-b, n-a
			}
			edges.offer(a, b, int(support[width]), mode.penalty(), len(tail), reverse, &errors)
		}
	}
}

// PlanVotes minimizes 6*m per table, (12*ceil(width/8)+1) per key
// and mode.penalty() per corrected bit under a 16-table cap. Matrix
// layout and bit coordinates match PlanSuffixes. Every core is nonempty.
func PlanVotes(packed []byte, m int, ids []byte, mode VoteMode) (VotePlan, bool) {
	if m <= 0 || m > 16384 || len(packed)%m != 0 || len(packed)/m > 16 || len(ids) < 1 || len(ids) > 128 || mode > VotesUpper {
		return VotePlan{}, false
	}
	var used [128]bool
	for _, j := range ids {
		if int(j/8) >= len(packed)/m || used[j] {
			return VotePlan{}, false
		}
		used[j] = true
	}
	var edges voteEdges
	rank := make([]byte, m)
	if mode != VotesLeft4 {
		edges.scan(packed, rank, ids, mode, false)
	}
	if mode >= VotesLeft4 {
		var rev [128]byte
		for j, x := range ids {
			rev[len(ids)-1-j] = x
		}
		edges.scan(packed, rank, rev[:len(ids)], mode, true)
	}
	return edges.solve(len(ids), m, mode.penalty()), true
}
