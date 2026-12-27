//go:build !armprobe || dualprobe

package indexpanel

// The two lower bounds hold for any sum of two axis tables, hence
// both the original one-axis control and the new two-axis predictor.
type DualGuard uint8

const (
	GuardNeither DualGuard = iota
	GuardWords
	GuardRectangles
	GuardBoth
)

// The first q entries of a column cost at least F = min(w,1+q-w).
// Indeed, round the common value p+H_0 to {0,1}. Any difference
// needs a low entry or one repair, and a rounded one needs p or H_0.
// F cannot fall as the prefix grows. For q >= ceil(m/2) the table
// length is q+2 as well. This argument also handles a constant column.
func (u *dualSearch) prefixReject(limit, unit int) bool {
	q := (u.m + 1) / 2
	total := 4 + unit*(q+2)
	for _, j := range u.reps[:u.distinct] {
		total += u.copies[j] * dualLiteral(u.dualOnes(j, q), q)
	}
	return total >= limit
}

// Bit j of diff[t] is the parity of the horizontal difference in
// input column j. Two stripes and two adjacent offsets form a rectangle.
// A predictor p+H+L has zero alternating sum on it, so an odd observed
// sum needs at least one repair. The rectangles used at a width are
// disjoint, even if the last stripe is short.
func horizontalDiff(x []int8, m, k int) []cutMask {
	diff := make([]cutMask, m-1)
	var last cutMask
	for t := range m {
		var v cutMask
		row := x[t*k : (t+1)*k]
		for _, a := range row[:min(k, 64)] {
			v.lo = (v.lo << 1) | uint64(a)
		}
		if k > 64 {
			for _, a := range row[64:] {
				v.hi = (v.hi << 1) | uint64(a)
			}
		}
		if t != 0 {
			diff[t-1] = last.xor(v)
		}
		last = v
	}
	return diff
}

func rectangleFloor(diff []cutMask, q, stop int) int {
	m := len(diff) + 1
	count := 0
	for t := 0; t+q < m; t += 2 * q {
		n := min(q, m-t-q)
		for j := t; j+1 < t+n; j += 2 {
			count += diff[j].xor(diff[j+q]).count()
			if count >= stop {
				return count
			}
		}
	}
	return count
}

func (u *dualSearch) rectangleReject(limit, unit int) bool {
	// Stop rather than charge this quadratic pass on long panels.
	// Beyond this range the word bound is the default early test.
	if u.m < 256 || u.m > 8192 || !u.prefixReject(limit, unit) {
		return false
	}
	diff := horizontalDiff(u.x, u.m, u.k)
	for q := 2; q < (u.m+1)/2; q++ {
		fixed := 4 + unit*(q+(u.m+q-1)/q)
		if fixed >= limit {
			continue
		}
		need := (limit - fixed + u.price - 1) / u.price
		if rectangleFloor(diff, q, need) < need {
			return false
		}
	}
	return true
}

func (u *dualSearch) reject(limit, unit int, guard DualGuard) bool {
	// At most one extra pass per enabled detector. A false result only
	// means the original search still has to run.
	return guard&GuardWords != 0 && u.dualReject(limit, unit) ||
		guard&GuardRectangles != 0 && u.rectangleReject(limit, unit)
}

// PackGuarded is a setup-only ablation with ordinary external tables.
// A rejected input must choose the same fallback, including its header.
func PackGuarded(x []int8, m, k int, single bool, guard DualGuard) (*RaggedPlan, error) {
	return packDual(x, m, k, AxisMin, 9, single, guard)
}

// PackRaggedGuarded applies both safe early exits to the original
// one-axis search, without changing its multiplication or tie rules.
func PackRaggedGuarded(x []int8, m, k int, mode AxisMode) (*RaggedPlan, error) {
	return packDual(x, m, k, mode, 9, true, GuardBoth)
}

func PackLeftGuarded(x []int8, m, k int, mode AxisMode) (*InsidePlan, error) {
	p, e := packDual(x, m, k, mode, 1, true, GuardBoth)
	if e != nil {
		return nil, e
	}
	return p.Inside(p.Encoded()), nil
}
