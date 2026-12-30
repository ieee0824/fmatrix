//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe)

package indexpanel

import "encoding/binary"

// A group is omitted from the regular gather only if its dictionary
// contains an actual zero mask. No information is discarded.
type RelayMode uint8

const (
	RelayKeep    RelayMode = iota // ordinary scan using the same wrapper
	RelayEvents                   // correct all nonzero omitted IDs individually
	RelayCover                    // maximize the number assigned at each successive host
	RelayProfit                   // one extra pair costs as much as one correction
	RelaySpace                    // charge five corrections for an extra pair
	RelayRewrite                  // as Profit, allow a sole unconditional in-place pair
)

type RelayPlan struct {
	m, k int
	data []byte
}

const relayHeader = 8
const relayMeta = 6

func (p *RelayPlan) Bytes() int  { return len(p.data) }
func (p *RelayPlan) Groups() int { return int(p.data[0]&15) + 1 - int(p.data[1]) }
func (p *RelayPlan) WorkLen4() int {
	return 64*(1+int(p.data[0]>>4)) + 2*int(binary.LittleEndian.Uint16(p.data[4:]))
}

type relayBuild struct {
	groups       [16]peelTable
	links        [16]relayLinks
	used         [16]peelMask
	drop, events int
	zero         byte
}

// Prefer the largest number of zero contributions. Ties retain the
// original prefix order, before any reordering for address arithmetic.
func (s *relayBuild) selectDrop(n int) {
	best := 0
	for j, g := range s.groups[:n] {
		for z, t := range g.terms {
			if t != (peelMask{}) {
				continue
			}
			count := 0
			for _, v := range g.code {
				if v == byte(z) {
					count++
				}
			}
			if count > best {
				best, s.drop, s.zero = count, j, byte(z)
				s.events = len(g.code) - count
			}
			break
		}
	}
}

// Visit the dictionaries with the largest headroom first. Their
// capacities do not depend on the final dynamically chosen pitch.
func (s *relayBuild) allocate(n int, rows []peelMask, mode RelayMode) {
	var hosts [16]int
	cnt := 0
	for i := range n {
		if i == s.drop {
			continue
		}
		j := cnt
		for j > 0 && len(s.groups[hosts[j-1]].terms) > len(s.groups[i].terms) {
			hosts[j] = hosts[j-1]
			j--
		}
		hosts[j] = i
		cnt++
	}
	var selector relaySelector
	d := s.groups[s.drop].code
	live := relayRows(rows, d, s.zero)
	price := uint32(1)
	if mode == RelayCover {
		price = 0
	} else if mode == RelaySpace {
		price = 5
	}
	for _, j := range hosts[:cnt] {
		if len(live) == 0 {
			break
		}
		h := s.groups[j]
		s.links[j], live = selector.take(live, h.code, d, s.zero, len(h.terms), price, mode == RelayRewrite)
	}
	s.events = len(live)
}

// PackRelay uses disjoint prefix dictionaries, independently of which
// rows later consume pairs. The original input remains unchanged.
func PackRelay(a []int8, m, k, start int, mode RelayMode) (*RelayPlan, error) {
	if mode > RelayRewrite || start < 0 || start >= k {
		return nil, ErrShape
	}
	rows, active, err := panelRows(a, m, k)
	if err != nil {
		return nil, err
	}
	var s relayBuild
	var b shortBuilder
	s.drop = -1
	for j := range k / 8 {
		s.groups[j], active = b.take(rows, active, k, start, ShortTrack)
		if active == (peelMask{}) {
			n := j + 1
			if n > 1 && mode != RelayKeep {
				s.selectDrop(n)
			}
			if s.drop >= 0 && mode != RelayEvents {
				s.allocate(n, rows, mode)
			}
			return s.emit(n, m, k)
		}
	}
	return nil, ErrShape
}

// Layout: header, six-byte descriptors, original dictionaries, aligned
// pairs (new entries followed by rewrites), word-aligned row IDs, and
// nonempty correction stream with one count per 256 rows. The dropped
// dictionary is last and stored immediately after the active table span.
func (s *relayBuild) emit(n, m, k int) (*RelayPlan, error) {
	var ids, sizes [16]int
	dict, peak, pairs, g := relayHeader+n*relayMeta, 0, 0, 0
	for i, t := range s.groups[:n] {
		if i != s.drop {
			ids[g] = i
			sizes[g] = len(t.terms) + len(s.links[i].extra)
			g++
		}
		for _, x := range t.terms {
			for j, v := range x {
				s.used[i][j] |= v
			}
		}
		if s.used[i] == (peelMask{}) {
			s.used[i][0] = 1
		}
		size := (s.used[i].width() + 7) / 8
		dict += (8 + len(t.terms)) * size
		peak = max(peak, size)
		pairs += len(s.links[i].extra) + len(s.links[i].rewrite)
	}
	order := stripChoose(sizes[:g], StripWeave)
	for j := range g {
		order.ids[j] = ids[order.ids[j]]
	}
	qd := 0
	if s.drop >= 0 {
		order.ids[g] = s.drop
		qd = len(s.groups[s.drop].terms)
	}
	pairAt := (dict + 1) &^ 1
	rowAt := (pairAt + 2*pairs + 3) &^ 3
	end := rowAt + g*m
	if s.events > 0 {
		end = (end+1)&^1 + 2*((m+255)/256+s.events)
	}
	data := make([]byte, end)
	data[0], data[1] = byte(n-1)|byte(peak-1)<<4, byte(n-g)
	binary.LittleEndian.PutUint16(data[2:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[4:], uint16(order.end+qd))
	binary.LittleEndian.PutUint16(data[6:], uint16(qd))
	at := relayHeader + n*relayMeta
	for j, i := range order.ids[:n] {
		t, l := s.groups[i], s.links[i]
		w := s.used[i].width()
		pos := relayHeader + j*relayMeta
		off := order.offsets[j]
		data[pos], data[pos+1], data[pos+2], data[pos+3] = byte(w), byte(len(t.terms)-1), off, byte(len(l.extra))
		binary.LittleEndian.PutUint16(data[pos+4:], uint16(len(l.rewrite)))
		stop := at + (8+len(t.terms))*((w+7)/8)
		jumpWrite(data[at:stop], t.terms, s.used[i])
		at = stop
		if j == g {
			continue
		}
		for _, list := range [2][]uint16{l.extra, l.rewrite} {
			for _, pair := range list {
				binary.LittleEndian.PutUint16(data[pairAt:], pair)
				pairAt += 2
			}
		}
		for row, x := range t.code {
			if int(x) >= len(t.terms)+len(l.extra) || int(off)+int(x) > 255 {
				return nil, ErrShape
			}
			data[rowAt+g*row+j] = off + x
		}
	}
	if s.events > 0 {
		d := s.groups[s.drop].code
		index := (rowAt + g*m + 1) &^ 1
		for start := 0; start < m; start += 256 {
			header := index
			index += 2
			for i, x := range d[start:min(m, start+256)] {
				if x != s.zero {
					data[index], data[index+1] = byte(i), x
					index += 2
				}
			}
			binary.LittleEndian.PutUint16(data[header:], uint16((index-header-2)/2))
		}
		if index != end {
			return nil, ErrShape
		}
	}
	return &RelayPlan{m, k, data}, nil
}
