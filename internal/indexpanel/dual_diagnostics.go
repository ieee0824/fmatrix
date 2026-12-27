//go:build !armprobe

package indexpanel

// GuardResults reports which sufficient tests independently prove
// fallback at the external-table byte price. Measurements of packing
// call PackGuarded alone, without this diagnostic pass.
func GuardResults(x []int8, m, k int) (DualGuard, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k {
		return GuardNeither, ErrShape
	}
	b, d, e := axisInput(x, m, k, 3)
	if e != nil {
		return GuardNeither, e
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = m * d
	}
	if m < 3 || limit == 0 {
		return GuardNeither, nil
	}
	u := dualSearch{raggedBuilder: newRagged(b), x: x}
	flags := GuardNeither
	if u.dualReject(limit, 9) {
		flags |= GuardWords
	}
	if u.rectangleReject(limit, 9) {
		flags |= GuardRectangles
	}
	return flags, nil
}
