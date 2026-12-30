package factorgrid

// A price table retains a cut for every interval. Reuse the arrays
// across passes. The first candidate for an interval overwrites
// the previous pass. Leaf costs remain zero.
type trainTable struct {
	d      int
	splits []int
	prices []int64
}

func newTrainTable(d int) trainTable {
	return trainTable{d, make([]int, d*d), make([]int64, d*d)}
}

func (p trainTable) offer(l, t, r int, price int64, first bool) {
	at := l*p.d + r - 1
	old := p.splits[at]
	price += p.prices[l*p.d+t-1] + p.prices[t*p.d+r-1]
	if first || price < p.prices[at] || price == p.prices[at] && (min(t-l, r-t) > min(old-l, r-old) || min(t-l, r-t) == min(old-l, r-old) && t < old) {
		p.prices[at] = price
		p.splits[at] = t
	}
}

// Known local prices describe splits, not entire subtrees. Once an
// interval has two ways to finish, either may be used by every
// enclosing candidate. No unseen split is needed to recombine them.
func (z *trainSweep) stitch(opt MergeTrainOptions, s *MergeTrainStats) []int {
	d := z.d
	book := make([][]trainNode, d*d)
	marked := make([]int, d)
	value := make([]int64, d)
	low, high, line := newTrainTable(d), newTrainTable(d), newTrainTable(d)
	best := newTrainTable(d)
	linear := MergeTrainOptions{Mode: TrainLinear, Static: opt.Static}
	for pass := 0; pass < min(opt.Recheck, d); pass++ {
		clear(marked)
		z.scan(opt.Mode, func(l, t, r int, q trainCell) {
			pos := l*d + r - 1
			first := t == l+1
			if first {
				for _, n := range book[pos] {
					marked[n.t] = pos
					value[n.t] = n.price
				}
			}
			lo, hi := q.prices(z.width, opt)
			_, fl := q.prices(z.width, linear)
			if marked[t] == pos {
				lo = value[t]
				hi = lo
				fl = 5 * lo
			}
			low.offer(l, t, r, lo, first)
			high.offer(l, t, r, hi, first)
			line.offer(l, t, r, fl, first)
		})
		// All priced and unpriced splits retain the 6/5 sandwich.
		s.Rechecks++
		s.Lower = uint64(low.prices[d-1])
		if pass > 0 && s.Lower == s.Upper {
			break
		}
		for _, target := range []*trainTable{&low, &high, &line} {
			price := uint64(z.replay(target.splits, opt.Static, func(q trainNode) {
				pos := q.l*d + q.r - 1
				book[pos] = append(book[pos], q)
			}))
			if pass == 0 && target == &low || price < s.BestSingle {
				s.BestSingle = price
			}
		}
		for r := 2; r <= d; r++ {
			for l := r - 2; l >= 0; l-- {
				for j, q := range book[l*d+r-1] {
					best.offer(l, q.t, r, q.price, j == 0)
				}
			}
		}
		s.Upper = uint64(best.prices[d-1])
		if s.Upper == s.Lower {
			break
		}
	}
	return best.splits
}
