//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && censusprobe)

package indexpanel

import (
	"math/bits"

	"fmatrix/internal/coindex"
)

// Each row of this bank represents a parent tuple. Its 16 halfwords
// record the labels that occurred alongside the parent in each column.
// The table occupies 8 KiB even for a full 16-by-16 parent alphabet.
type censusBank [256][8]uint32

func (b *censusBank) collect(rows []byte, n, i, j int, mask byte, expand *[256]uint32) {
	// i and j are always in range; keep the checks out of the unrolled path.
	if n == 16 && uint(i) < 16 && uint(j) < 16 {
		for len(rows) >= 16 {
			v := &b[rows[i]&15|(rows[j]<<4)&mask]
			v[0] |= expand[rows[0]]
			v[1] |= expand[rows[2]]
			v[2] |= expand[rows[4]]
			v[3] |= expand[rows[6]]
			v[4] |= expand[rows[8]]
			v[5] |= expand[rows[10]]
			v[6] |= expand[rows[12]]
			v[7] |= expand[rows[14]]
			rows = rows[16:]
		}
		return
	}
	for len(rows) > 0 {
		v := &b[rows[i]&15|(rows[j]<<4)&mask]
		for k := 0; k < n; k += 2 {
			v[k/2] |= expand[rows[k]]
		}
		rows = rows[n:]
	}
}

func (b *censusBank) count(column, limit int) uint16 {
	total := 0
	shift := uint(column&1) * 16
	for z := 0; z < limit; z++ {
		total += bits.OnesCount16(uint16(b[z][column/2] >> shift))
		if total >= 257 {
			return 257
		}
	}
	return uint16(total)
}

// Every triple contains a pair in the same half. If it lies entirely
// in one half, only its first two columns report it. Otherwise its
// same-half pair reports it, even when the extension precedes both.
func fanCensus(rows []byte, n int, gate bool, c *coindex.TripleCosts) {
	var expand [256]uint32
	for x := range expand {
		expand[x] = 1<<(x&15) | 1<<(16+(x>>4))
	}
	var bank censusBank
	for i := 0; i+1 < n; i++ {
		q := int(c.Single[i])
		clear(bank[:q])
		bank.collect(rows, n, i, i, 0, &expand)
		for j := i + 1; j < n; j++ {
			*c.Pair(i, j) = bank.count(j, q)
		}
	}
	first := len(rows)
	if gate && first > 512*n {
		first = 512 * n
	}
	for side := 0; side < 2; side++ {
		lo, hi := 0, n/2
		if side != 0 {
			lo, hi = n/2, n
		}
		for i := lo; i < hi; i++ {
			for j := i + 1; j < hi; j++ {
				// Precompute addresses once, including the nonconsecutive
				// labels sorted by their true order in the panel.
				var dst [16]*uint16
				for k := 0; k < lo; k++ {
					dst[k] = c.Triple(k, i, j)
				}
				for k := j + 1; k < n; k++ {
					dst[k] = c.Triple(i, j, k)
				}
				q := 16 * int(c.Single[j])
				clear(bank[:q])
				bank.collect(rows[:first], n, i, j, 0xf0, &expand)
				more := false
				for k, out := range dst[:n] {
					if out == nil {
						continue
					}
					*out = bank.count(k, q)
					if *out <= 256 {
						more = true
					}
				}
				if first == len(rows) || !more {
					continue
				}
				bank.collect(rows[first:], n, i, j, 0xf0, &expand)
				for k, out := range dst[:n] {
					if out != nil && *out <= 256 {
						*out = bank.count(k, q)
					}
				}
			}
		}
	}
}
