//go:build arm.6 && armprobe && compact512probe && positionprobe && pairs512probe && arborprobe && !purego

package indexpanel

import "fmatrix/internal/arbor"

// PackCompactAhead512 pairs the new direct packer with the already tested
// prefetch schedule. It transfers the same backing buffer to the reader.
func PackCompactAhead512(a []int8, m, k int, r *arbor.Recipe, extra []byte, hint int) (*Position512, error) {
	p, err := PackCompact512(a, m, k, PairsSerial, r, extra, hint)
	if err != nil {
		return nil, err
	}
	p.mode |= positionAlt
	return (*Position512)(p), nil
}
