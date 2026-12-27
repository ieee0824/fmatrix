//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && censusprobe)

package indexpanel

import "fmatrix/internal/coindex"

// CensusMode changes only how the distinct keys are counted at setup.
// Every successful plan must be byte-identical to PackTrios(..., TrioOps).
type CensusMode uint8

const (
	CensusHash CensusMode = iota
	CensusRules
	CensusBits
	CensusFan
	CensusGate
	CensusUnique
)

// PackCensus accepts 1..16 groups of 8 binary columns, in their original order.
func PackCensus(a []int8, m, k int, mode CensusMode) (*TrioPlan, error) {
	if k%8 != 0 || mode > CensusUnique {
		return nil, ErrShape
	}
	if mode == CensusHash {
		return PackTrios(a, m, k, TrioOps)
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	var s trioSet
	var c coindex.TripleCosts
	s.census(src.rows, k/8, mode, &c)
	return s.emitTrios(src, TrioOps, &c)
}

// census owns the packed bytes throughout construction. Small-alphabet
// relabeling is reversible. The emitter sees the exact original masks.
func (s *trioSet) census(rows []byte, n int, mode CensusMode, c *coindex.TripleCosts) {
	if mode == CensusUnique && len(rows) > 512*n {
		s.censusDistinct(rows, n, c)
		return
	}
	s.censusAll(rows, n, mode, c)
}

// Try the first 512 different complete rows. This reduces support counting
// only; even when it succeeds the actual objective still uses all m rows.
func (s *trioSet) censusDistinct(rows []byte, n int, c *coindex.TripleCosts) {
	var values [512 * 16]byte
	var index [1024]uint16
	used := 0
	for off := 0; off < len(rows); off += n {
		row := rows[off : off+n]
		key := uint32(2166136261)
		for _, b := range row {
			key = (key ^ uint32(b)) * 16777619
		}
		for h := key >> 22; ; h = (h + 1) & 1023 {
			id := int(index[h]) - 1
			if id < 0 {
				if used == 512 {
					s.censusAll(rows, n, CensusGate, c)
					return
				}
				copy(values[n*used:n*(used+1)], row)
				used++
				index[h] = uint16(used)
				break
			}
			prev := values[id*n : (id+1)*n]
			j := 0
			for j < n && row[j] == prev[j] {
				j++
			}
			if j == n {
				break
			}
		}
	}
	s.censusAll(values[:used*n], n, CensusGate, c)
}

func (s *trioSet) censusAll(rows []byte, n int, mode CensusMode, c *coindex.TripleCosts) {
	if mode > CensusRules && smallCensus(rows, n, mode, c) {
		return
	}
	s.costs(rows, n, TrioPair, c)
	for k := 2; k < n; k++ {
		for j := 1; j < k; j++ {
			for i := 0; i < j; i++ {
				p, q, r := *c.Pair(i, j), *c.Pair(i, k), *c.Pair(j, k)
				// When Qij = Qi, each i determines its j, so the
				// projection onto (i,k) already distinguishes (i,j,k).
				var count uint16
				switch {
				case max(p, q, r) > 256:
					count = 257
				case p == c.Single[i] || r == c.Single[k]:
					count = q
				case p == c.Single[j] || q == c.Single[k]:
					count = r
				case q == c.Single[i] || r == c.Single[j]:
					count = p
				default:
					g := coindex.Part{ID: [3]uint8{uint8(i), uint8(j), uint8(k)}, Size: 3}
					count = uint16(s.scan(rows, n, g, nil, 0, 0))
				}
				*c.Triple(i, j, k) = count
			}
		}
	}
}

func smallCensus(rows []byte, n int, mode CensusMode, c *coindex.TripleCosts) bool {
	var rank [16][256]byte
	var value [16][16]byte
	var size [16]uint16
	for off := 0; off < len(rows); off += n {
		for j, x := range rows[off : off+n] {
			if rank[j][x] != 0 {
				continue
			}
			if size[j] == 16 {
				return false
			}
			value[j][size[j]] = x
			size[j]++
			rank[j][x] = byte(size[j])
		}
	}
	c.Single = size
	// Each low nibble holds its own ID. An even slot also carries
	// the next ID in its high nibble, for a fused lookup of two masks.
	for off := 0; off < len(rows); off += n {
		row := rows[off : off+n]
		for j, x := range row {
			row[j] = rank[j][x] - 1
		}
		for j := 1; j < n; j += 2 {
			row[j-1] |= row[j] << 4
		}
	}
	if mode == CensusBits {
		bitsCensus(rows, n, c)
	} else {
		fanCensus(rows, n, mode != CensusFan, c)
	}
	for off := 0; off < len(rows); off += n {
		row := rows[off : off+n]
		for j, v := range row {
			row[j] = value[j][v&15]
		}
	}
	return true
}

func bitsCensus(rows []byte, n int, c *coindex.TripleCosts) {
	var present [128]uint32
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			clear(present[:8])
			var count uint16
			for r := rows; len(r) > 0; r = r[n:] {
				k := r[i]&15 | r[j]<<4
				bit := uint32(1) << (k & 31)
				if present[k>>5]&bit == 0 {
					present[k>>5] |= bit
					count++
				}
			}
			*c.Pair(i, j) = count
			for k := j + 1; k < n; k++ {
				clear(present[:8*c.Single[k]])
				count = 0
				for r := rows; len(r) > 0; r = r[n:] {
					id := uint16(r[i]&15|r[j]<<4) | uint16(r[k]&15)<<8
					bit := uint32(1) << (id & 31)
					if present[id>>5]&bit == 0 {
						present[id>>5] |= bit
						count++
						if count == 257 {
							break
						}
					}
				}
				*c.Triple(i, j, k) = count
			}
		}
	}
}
