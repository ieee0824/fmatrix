//go:build armprobe || chainbench

package blockdot

// PickGuardedShare4 chooses from three plans using only the left input.
// Each eligible table in either search costs at most the direct records
// in both prepared bytes (including workspace) and logical access bytes.
// Explicitly offering direct also caps the modeled A32 product steps.
// This guarantee does not include preparation or elapsed time.
func PickGuardedShare4(src []int8, m, k int) (*Share4, ShareRule) {
	s := newPricedColumns(src, m, k)
	if s == nil {
		return nil, ShareDirect
	}
	est := s.estimator()
	best, selected := s.unshared(), ShareDirect
	for _, r := range [...]ShareRule{ShareGuarded, ShareA32} {
		q := est.estimate(r.price())
		if q.sets <= 65536 && (q.steps < best.steps || q.steps == best.steps && q.bytes < best.bytes) {
			best, selected = q, r
		}
	}
	return s.emit(best), selected
}
