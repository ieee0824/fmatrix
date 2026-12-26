package scanbound

// BudgetCost compares starts at either endpoint (End) with a free choice of
// the initial row (Free). ExactEnd and ExactFree use exactly the given number
// of intervals. End and Free may use fewer.
type BudgetCost struct {
	End, Free           int64
	ExactEnd, ExactFree int64
}

// BudgetCosts returns the minimum reference counts for each positive interval
// budget up to min(limit, len(rows)). Entry k-1 is for k intervals. There is
// no charge for headers or for keeping an interior start available. The scan
// takes O(n*limit) time and O(limit) space and returns costs only.
func BudgetCosts(rows []Step, limit int) []BudgetCost {
	return budgets(len(rows), limit, func(i int) Directed { return referenceStep(rows, i, false) })
}

// DirectedBudgets is BudgetCosts with separate forward and backward charges.
func DirectedBudgets(rows []Directed, limit int) []BudgetCost {
	return budgets(len(rows), limit, func(i int) Directed { return rows[i] })
}

func budgets(n, limit int, at func(int) Directed) []BudgetCost {
	if limit < 1 || n > 65536 {
		panic("scanbound: invalid interval budget or row count")
	}
	limit = min(limit, n)
	type minima struct{ left, right, base, rooted int64 }
	state := make([]minima, limit)
	out := make([]BudgetCost, limit)
	var f, b int64
	for i := range n {
		row := at(i)
		if i == 0 && (row.Forward|row.Backward) != 0 {
			panic("scanbound: first row has no incoming edge")
		}
		d := int64(row.Start)
		f += int64(row.Forward)
		b += int64(row.Backward)
		// Descending order keeps the k-1 interval optimum for rows[:i].
		for j := min(i, limit-1); j >= 0; j-- {
			s := &state[j]
			if j == 0 && i == 0 {
				*s = minima{left: d, rooted: d}
			} else if j > 0 {
				// Start the last interval at i. Remove the incoming
				// edge along with the rest of the prefix edge sum.
				left := out[j-1].ExactEnd - f + d
				right := out[j-1].ExactEnd - b
				base := out[j-1].ExactFree - b
				if i == j {
					*s = minima{left, right, base, base + b + d - f}
				} else {
					s.left = min(s.left, left)
					s.right = min(s.right, right)
					s.base = min(s.base, base)
				}
			}
			// The initial row may be anywhere from the last cut
			// through i. Test i after admitting the new cut.
			s.rooted = min(s.rooted, s.base+b+d-f)
			out[j].ExactEnd = min(s.left+f, s.right+b+d)
			out[j].ExactFree = f + s.rooted
		}
	}
	for i := range out {
		out[i].End, out[i].Free = out[i].ExactEnd, out[i].ExactFree
		if i > 0 {
			out[i].End = min(out[i].End, out[i-1].End)
			out[i].Free = min(out[i].Free, out[i-1].Free)
		}
	}
	return out
}

// BudgetWorst returns the sharp ratio End(k+extra)/Free(k) for reference
// counts with no restriction on the total number of rows. A zero denominator
// in an instance means that both costs are zero. See docs/SCAN_BUDGET.md.
func BudgetWorst(k, extra int) (num, den int64) {
	if k < 1 || k > 65536 || extra < 0 {
		panic("scanbound: invalid interval budgets")
	}
	if extra >= (k+2)/3 {
		return 4, 3
	}
	num, den = 3*int64(k)-int64(extra), 2*int64(k)
	a, b := num, den
	for b != 0 {
		a, b = b, a%b
	}
	return num / a, den / a
}
