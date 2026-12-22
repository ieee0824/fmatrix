package residual

import (
	"errors"
	"math"
)

// ErrBudget means the requested fixed centers need more events than allowed.
var ErrBudget = errors.New("residual: event budget exceeded")

type fitPolicy struct {
	// Prefer a constant state on cost ties. When fixed is true, use
	// only constant states and enforce the remaining event budget.
	prefer, fixed bool
	left          int64
}

// PreferConstant has the same minimum event objective as Separate.
// A coordinate is given a constant baseline when its best constant
// encoding attains that minimum. The right factor can then sometimes
// omit the entire bitmap and prefix scan. No dense input is needed.
func (p *Plan) PreferConstant() (*StateProduct, error) {
	return p.separate(&fitPolicy{prefer: true})
}

// Center uses one common row of A and one common column of B with
// independent sparse exceptions. At most maxValues events in total
// may be written. Zero sets the limit to the original change count.
// Input paths must be complete. On an inexact subtraction the affected
// coordinate uses zero as its center and counts as a fallback.
// With no fallbacks, product count is minimal among fixed centers.
func (p *Plan) Center(maxValues int64) (*StateProduct, error) {
	if maxValues < 0 {
		return nil, ErrOptions
	}
	if maxValues == 0 {
		maxValues = int64(len(p.left.value)) + int64(len(p.right.value))
	}
	return p.separate(&fitPolicy{fixed: true, left: maxValues})
}

// Include the initial zero as an extra observation. Thus the cost of
// center c is m+1-frequency(c), including the possible initial update.
// Count whole runs before allocating space for their exceptions.
func modeOfRuns(list []entry, m uint32) (center float32, cost int64, fallback bool, err error) {
	counts := make(map[float32]uint32)
	counts[0] = list[0].j + 1
	var x float32
	for i, e := range list {
		if !exact(x, -e.x) {
			return 0, 0, false, ErrChanges
		}
		x += e.x
		end := m
		if i+1 < len(list) {
			end = list[i+1].j
		}
		counts[x] += end - e.j
	}
	high := counts[0]
	for v, n := range counts {
		if n > high || n == high && math.Float32bits(v) < math.Float32bits(center) {
			center, high = v, n
		}
	}
	for v := range counts {
		if !exact(v, center) {
			return 0, int64(m) + 1 - int64(counts[0]), true, nil
		}
	}
	return center, int64(m) + 1 - int64(high), false, nil
}

func appendCentered(log []event, list []entry, t, m uint32, center float32) []event {
	if center != 0 {
		log = append(log, event{-1, entry{t, center}})
	}
	var x float32
	var start uint32
	for i := 0; i <= len(list); i++ {
		end := m
		if i < len(list) {
			end = list[i].j
		}
		if x != center {
			d := x - center
			for j := start; j < end; j++ {
				log = append(log, event{int32(j), entry{t, d}})
			}
		}
		if i < len(list) {
			x += list[i].x
		}
		start = end
	}
	return log
}

func (policy *fitPolicy) fit(f *pathFitter, log []event, list []entry, t uint32) ([]event, bool, error) {
	if policy == nil {
		return f.append(log, list, t)
	}
	begin := len(log)
	var fallback bool
	if !policy.fixed {
		var err error
		log, fallback, err = f.append(log, list, t)
		if err != nil || !policy.prefer {
			return log, fallback, err
		}
	}
	center, cost, inexact, err := modeOfRuns(list, f.m)
	if err != nil {
		return nil, false, err
	}
	if policy.fixed {
		if cost > policy.left {
			return nil, false, ErrBudget
		}
		policy.left -= cost
		fallback = inexact
	} else if inexact || cost > int64(len(log)-begin) {
		return log, fallback, nil
	}
	// No writes to the optimal path until we know the fixed center
	// can replace it. A fallback may have hidden a still cheaper path.
	return appendCentered(log[:begin], list, t, f.m, center), fallback, nil
}
