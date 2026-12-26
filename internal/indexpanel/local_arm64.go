//go:build !purego && !armprobe

package indexpanel

import "math"

//go:noescape
func localCodes(dst *uint32, cols, label *byte, bias *uint16, rows int) (ok bool)

// PackQuotaVector produces exactly the same three words as PackQuotaLocal.
// Validate ascending positions as part of the SIMD adjacency pass.
func PackQuotaVector(cols []byte, m, k, d int) (*Quota, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != m*16 {
		return nil, ErrShape
	}
	var h localRanks
	h.init()
	p := &Quota{words: make([]uint32, 3*m), pairs: 6}
	if !localCodes(&p.words[0], &cols[0], &h.label[0], &h.bias[0], m) {
		return nil, ErrShape
	}
	return p, nil
}
