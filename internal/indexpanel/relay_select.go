//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe)

package indexpanel

import "slices"

// An extra slot or an in-place change consumes a pair of unshifted,
// local dictionary IDs. The low byte denotes the surviving group.
type relayLinks struct {
	extra, rewrite []uint16
}

// Reuse the disposable input masks as a list of live rows (field 0)
// and per-host chains (field 1). No 256 by 256 count matrix. These
// six arrays occupy 3,840 bytes, independently of the row count.
type relaySelector struct {
	head, count, best          [256]uint32
	touched, assigned, blocked [256]byte
}

// A larger unsigned score wins. Counts are 1..65536. Resolve ties
// by smaller host ID then smaller dropped ID. Zero is a valid score.
func relayScore(n uint32, x, z byte) uint32 {
	return (n-1)<<16 | uint32(^(uint16(x)<<8 | uint16(z)))
}

// Retain the highest capacity scores in a min-heap. Each distinct
// pair is considered exactly once per host.
func (s *relaySelector) offer(n, capacity int, score uint32) int {
	if n < capacity {
		i := n
		for i > 0 {
			p := (i - 1) / 2
			if s.best[p] <= score {
				break
			}
			s.best[i] = s.best[p]
			i = p
		}
		s.best[i] = score
		return n + 1
	}
	if n == 0 || score <= s.best[0] {
		return n
	}
	i := 0
	for 2*i+1 < n {
		j := 2*i + 1
		if j+1 < n && s.best[j+1] < s.best[j] {
			j++
		}
		if s.best[j] >= score {
			break
		}
		s.best[i] = s.best[j]
		i = j
	}
	s.best[i] = score
	return n
}

func relayRows(space []peelMask, drop []byte, zero byte) []peelMask {
	n := 0
	for i, z := range drop {
		if z != zero {
			space[n][0] = uint32(i)
			n++
		}
	}
	return space[:n]
}

// Choose a host's best remaining pairs at unit row value and an
// integer price per added slot. Every group gets its own budget.
// Only original, not previously modified, IDs are used as sources.
func (s *relaySelector) take(space []peelMask, host, drop []byte, zero byte, q int, price uint32, reuse bool) (relayLinks, []peelMask) {
	var links relayLinks
	if len(space) == 0 || q == 256 && !reuse {
		return links, space
	}
	clear(s.head[:q])
	for j := range space {
		x := host[space[j][0]]
		space[j][1] = s.head[x]
		s.head[x] = uint32(j + 1)
	}
	if reuse {
		// A zero in drop also marks rows already assigned elsewhere.
		// No original slot used by such a row is safe to overwrite.
		clear(s.blocked[:q])
		for i, z := range drop {
			if z == zero {
				s.blocked[host[i]] = 1
			}
		}
	}
	n := 0
	for x, start := range s.head[:q] {
		if start == 0 {
			continue
		}
		used := 0
		for t := start; t != 0; {
			v := &space[t-1]
			z := drop[v[0]]
			if s.count[z] == 0 {
				s.touched[used] = z
				used++
			}
			s.count[z]++
			t = v[1]
		}
		if reuse && used == 1 && s.blocked[x] == 0 && s.count[s.touched[0]] > price {
			z := s.touched[0]
			links.rewrite = append(links.rewrite, uint16(x)|uint16(z)<<8)
			for t := start; t != 0; {
				v := &space[t-1]
				drop[v[0]] = zero
				t = v[1]
			}
			s.count[z] = 0
			continue
		}
		for _, z := range s.touched[:used] {
			if s.count[z] > price {
				n = s.offer(n, 256-q, relayScore(s.count[z], byte(x), z))
			}
			s.count[z] = 0
		}
	}
	if n > 0 {
		links.extra = s.apply(space, host, drop, zero, q, n)
	}
	if n == 0 && len(links.rewrite) == 0 {
		return links, space
	}
	left := 0
	for i := range space {
		row := space[i][0]
		if drop[row] != zero {
			space[left][0] = row
			left++
		}
	}
	return links, space[:left]
}

// The scores are no longer needed once the heap is sorted. Reuse
// its high half for a linked list of pairs per host ID and the now
// empty histogram as list heads. Only touched codes need clearing.
func (s *relaySelector) apply(space []peelMask, host, drop []byte, zero byte, q, n int) []uint16 {
	slots := make([]uint16, n)
	slices.Sort(s.best[:n])
	for j := range n {
		key := ^uint16(s.best[n-1-j])
		slots[j] = key>>8 | key<<8
	}
	for j, pair := range slots {
		x := byte(pair)
		s.best[j] = s.count[x]<<16 | uint32(pair)
		s.count[x] = uint32(j + 1)
	}
	for x, start := range s.count[:q] {
		if start == 0 {
			continue
		}
		for t := start; t != 0; {
			v := s.best[t-1]
			s.assigned[byte(v>>8)] = byte(q) + byte(t-1)
			t = v >> 16
		}
		for t := s.head[x]; t != 0; {
			v := &space[t-1]
			i := v[0]
			if id := s.assigned[drop[i]]; id != 0 {
				host[i] = id
				drop[i] = zero
			}
			t = v[1]
		}
		for t := start; t != 0; {
			v := s.best[t-1]
			s.assigned[byte(v>>8)] = 0
			t = v >> 16
		}
		s.count[x] = 0
	}
	return slots
}
