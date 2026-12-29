//go:build !armprobe || (circuitprobe && overlapprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

// CircuitMode selects the schedule in the ARMv6 experiment. The first
// five schedules use exactly the original WindowStagger byte stream.
type CircuitMode byte

const (
	CircuitStagger CircuitMode = iota
	CircuitLast
	CircuitTail
	CircuitBoth
	CircuitLead
	CircuitChain
	CircuitRing
	CircuitPipe
)

type Circuit struct {
	m    int
	mode CircuitMode
	data []byte
}

// A symbol is an edge between two signs. The high bit stores the
// destination, and the preceding symbol supplies the source. The four
// edge kinds 00,01,10,11 denote +B,+prefix,-prefix,-B respectively.
type circuitScratch struct {
	kind [4][64]byte
	seq  [66]byte
}

func (s *circuitScratch) emit(v *turnParts) []byte {
	end := v.emit(s.seq[:], 128, TurnOrder)
	return s.order(s.seq[1:end])
}

// order accepts a path starting in state 0, with each byte's top
// bit indicating a crossing. It replaces that bit by the destination.
func (s *circuitScratch) order(row []byte) []byte {
	if len(row) < 12 {
		var sign byte
		for j, x := range row {
			sign ^= x & 128
			row[j] = x&127 | sign
		}
		return row
	}
	var count [4]int
	state := byte(0)
	for _, x := range row {
		next := state ^ (x >> 7)
		k := state<<1 | next
		s.kind[k][count[k]] = x&127 | next<<7
		count[k]++
		state = next
	}
	// Remove complete loops at either vertex first. If any more
	// independent words are needed, remove two pairs of crossings
	// per word. With >=12 terms left and <4 loops of each kind,
	// at least three pairs remain, so the head stays connected.
	words := len(row)/4 - 2
	pos := min(words, count[0]/4)
	neg := min(words-pos, count[3]/4)
	pairs := 2 * (words - pos - neg)
	a, b := count[0]-4*pos, count[3]-4*neg
	up, down := count[1]-pairs, count[2]-pairs
	i := copy(row, s.kind[0][:a])
	if up != 0 {
		row[i] = s.kind[1][0]
		i++
		i += copy(row[i:], s.kind[3][:b])
		for j := 0; j < down; j++ {
			row[i] = s.kind[2][j]
			i++
			if j+1 < up {
				row[i] = s.kind[1][j+1]
				i++
			}
		}
	}
	i += copy(row[i:], s.kind[0][a:count[0]])
	i += copy(row[i:], s.kind[3][b:count[3]])
	for j := 0; j < pairs; j++ {
		row[i], row[i+1] = s.kind[1][up+j], s.kind[2][down+j]
		i += 2
	}
	if i != len(row) {
		panic("invalid circuit partition")
	}
	return row
}

// PackCircuit stores m rows of 128 binary coefficients. It uses one
// byte per signed term and one byte per row, with no alignment padding.
func PackCircuit(a []int8, m, k int, mode CircuitMode) (*Circuit, error) {
	if k != 128 || m < 1 || m > len(a)/k || m*k != len(a) || mode > CircuitPipe {
		return nil, ErrShape
	}
	rows, err := packOctets(a, m, k, false, true)
	if err != nil {
		return nil, err
	}
	n := m
	for r := rows; len(r) > 0; r = r[16:] {
		v := turnMark(r[:16])
		n += v.plus + v.minus
	}
	out := windowWriter{make([]byte, n), 0, n}
	var scratch circuitScratch
	for r := rows; len(r) > 0; r = r[16:] {
		v := turnMark(r[:16])
		if mode < CircuitChain {
			out.write(&v, 128, WindowStagger, 0)
		} else {
			out.group(scratch.emit(&v), 0)
		}
	}
	if out.lo != out.hi || out.lo&3 != 0 {
		return nil, ErrShape
	}
	return &Circuit{m, mode, out.dst}, nil
}

func (p *Circuit) Bytes() int    { return len(p.data) }
func (p *Circuit) WorkLen4() int { return 1024 }

func (p *Circuit) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeCircuit(dst, b, w) {
		return nil
	}
	var prefix uint64
	for j := range 128 {
		x := codeInput(b, j, false)
		prefix = roundAdd(prefix, x, false)
		putRoundEntry(w, 2*j, x)
		putRoundEntry(w, 2*j+1, altMinus(prefix))
		putRoundEntry(w, 256+2*j, prefix)
		putRoundEntry(w, 257+2*j, altMinus(x))
	}
	lo, hi := 0, len(p.data)
	for i := range p.m {
		hi--
		h := p.data[hi]
		tail := int(h >> 5)
		state := 0
		var sum uint64
		for j := range windowCount(h) {
			var x byte
			if j < tail {
				hi--
				x = p.data[hi]
			} else {
				// Closed words recover their own incoming sign.
				if p.mode >= CircuitChain && j-tail >= 8 && (j-tail)%4 == 0 {
					state = int(p.data[lo+3] >> 7)
				}
				x = p.data[lo]
				lo++
			}
			next := int(x >> 7)
			sum = roundAdd(sum, roundEntry(w, 2*int(x&127)+256*next+state), false)
			state = next
		}
		projectStore(dst[4*i:], sum)
	}
	if lo != hi {
		return ErrShape
	}
	return nil
}
