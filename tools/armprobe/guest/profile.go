//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/proximity"
	"fmatrix/tools/armprobe/wire"
)

const profileMagic = 0x31465050 // PPF1

// Sparse input contains sorted column numbers and a cumulative end per
// row. Read each stored number once per radius; never scan empty ranges.
func repeatSparse(cols, ends []int, k int, p proximity.Policy) proximity.Profile {
	out := proximity.Profile{Segments: int64(len(ends) * (1 + (k-1)/p.Span)), ByRadius: make([]proximity.Count, p.Radius+1)}
	for r := range out.ByRadius {
		total, groups, lo := 0, 0, 0
		for _, hi := range ends {
			limit, n, last := p.Span, 0, -r-1
			for _, j := range cols[lo:hi] {
				if j >= limit {
					groups += n / 8
					total += n
					if r == 0 && n > 0 {
						out.Occupied++
					}
					n, last = 0, -r-1
					limit = (1 + j/p.Span) * p.Span
				}
				if j-last <= r {
					last = -r - 1
				} else {
					last = j
					n++
				}
			}
			if r == 0 && n > 0 {
				out.Occupied++
			}
			groups += n / 8
			total += n
			lo = hi
		}
		out.ByRadius[r] = proximity.Count{Records: int64(total), Groups: int64(groups), Tail: int64(total - 8*groups)}
	}
	return out
}

func profileCases(header []uint32) bool {
	if header[1] < 32 || header[1] > wire.MaxInput || header[3] > 3 {
		return false
	}
	methods := 4
	if header[3]&2 != 0 {
		methods = 6
	}
	calibrateBranches()
	pos, finish := uintptr(inputAddr+32), uintptr(inputAddr+header[1])
	for t := uint32(0); t < header[2]; t++ {
		if pos+32 > finish {
			return false
		}
		h := region[uint32](pos, 8)
		m, k, nnz, span, r := int(h[1]), int(h[2]), int(h[3]), int(h[4]), int(h[5])
		if m <= 0 || k <= 0 || k > 131071 || m > wire.MaxInput/k || nnz < 0 || nnz > wire.MaxWork/4 ||
			m > wire.MaxWork/4-nnz || r < 0 || r > 16384 || span <= 0 || span > k ||
			int(h[0]) != (32+m*k+31)&^31 || pos+uintptr(h[0]) > finish {
			return false
		}
		src := region[int8](pos+32, m*k)
		csr := region[int](workAddr, nnz+m)
		cols, ends := csr[:nnz:nnz], csr[nnz:]
		used := 0
		for i := range m {
			for j, v := range src[i*k : (i+1)*k] {
				if v != 0 {
					if used >= nnz {
						return false
					}
					cols[used] = j
					used++
				}
			}
			ends[i] = used
		}
		if used != nnz {
			return false
		}
		p := proximity.Policy{Span: span, Radius: r, Group: 8}
		put(t + 1)
		for j := range methods {
			id := j
			if header[3]&1 != 0 {
				id = methods - 1 - j
			}
			put(uint32(id))
			reset()
			var q proximity.Profile
			var err error
			switch id {
			case 0:
				start()
				q = blockdot.RepeatedProfile(src, m, k, p)
				end()
			case 1:
				start()
				q, err = proximity.Dense(src, m, k, p)
				end()
			case 2:
				start()
				q = repeatSparse(cols, ends, k, p)
				end()
			case 3:
				start()
				q, err = proximity.Sparse(cols, ends, k, p)
				end()
			case 4:
				start()
				q, err = proximity.CompactDense(src, m, k, p)
				end()
			case 5:
				start()
				q, err = proximity.CompactSparse(cols, ends, k, p)
				end()
			}
			if err != nil || len(q.ByRadius) != r+1 {
				return false
			}
			put(allocated())
			put(uint32(q.Segments))
			put(uint32(q.Occupied))
			for _, v := range q.ByRadius {
				put(uint32(v.Records))
				put(uint32(v.Groups))
				put(uint32(v.Tail))
			}
		}
		pos += uintptr(h[0])
	}
	return pos == finish
}
