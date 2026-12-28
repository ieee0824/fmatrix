//go:build !armprobe || (compact512probe && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
)

// PackCompact512 creates a Pairs512 in one of its existing three layouts.
// The reservation hint counts terms after all additional substitutions.
// The returned object has exactly the same reader as PackPairs512 and
// retains neither shared recipes nor the source matrix.
func PackCompact512(a []int8, m, k int, mode Pairs512Mode, r *arbor.Recipe, extra []byte, hint int) (*Pairs512, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != m*128 ||
		m > (int(^uint(0)>>1)-1024)/1024 || !r.Valid(128, arbor.Center) ||
		len(extra) > 512 || len(extra)&1 != 0 || len(extra) > 0 && r.Count() != 127 {
		return nil, ErrShape
	}
	for i := 0; i < len(extra); i += 2 {
		if extra[i] >= extra[i+1] || extra[i+1] == 255 {
			return nil, ErrShape
		}
	}
	end := 18 + 2*r.Count()
	start := end + len(extra)
	var data []byte
	var err error
	switch mode {
	case PairsSerial:
		data, err = serialFast512(a, m, r, extra, hint)
	case PairsHalf:
		data, err = halfFast512(a, m, r, extra, hint)
	case PairsBatch:
		start = (start + 3) &^ 3
		data, err = batchFast512(a, m, r, extra, hint)
	default:
		return nil, ErrShape
	}
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint16(data, uint16(r.Count()+len(extra)/2))
	copy(data[2:18], r[2:18])
	copy(data[18:end], r[arbor.Header:])
	copy(data[end:start], extra)
	return &Pairs512{data, m, start, mode}, nil
}
