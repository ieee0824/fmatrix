//go:build !armprobe || (seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// SignSeams splits the same 16-byte sign row into four 32-bit words.
// A word holds five Gray ranks. All reader schedules use the same bytes.
type SignSeams struct {
	data    []byte
	m, mode int
}

const (
	seamPlain = iota
	seamPair
	seamTurn
	seamShared
	seamShared2
	seamShared4
	seamModes
)

var seamWidths = [...]int{7, 7, 6, 6, 6}

func (p *SignSeams) Bytes() int { return len(p.data) }
func (p *SignSeams) WorkLen4() int {
	if p.mode >= seamShared {
		return 2 * 446
	}
	return 2 * 448
}

// Within each group convert sign bits to the binary rank of the
// corresponding reflected Gray word. Never propagate across a group.
func seamRanks(word uint32) uint32 {
	word ^= (word >> 1) & 0x7df7dfbf
	word ^= (word >> 2) & 0x3cf3cf9f
	word ^= (word >> 4) & 0x0c30c387
	// Reverse A,C for negative offsets. Reversing the top E lets BIC
	// supply the extra address bit without reading beyond the word.
	return word ^ 0xfc0fc07f
}

// PackSignSeams accepts 128 columns in {-1,+1}. The modes compare
// direct addressing, two rows, alternating directions, and coincident
// endpoints with one, two or four rows per iteration.
func PackSignSeams(a []int8, m, k, mode int) (*SignSeams, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m || mode < 0 || mode >= seamModes {
		return nil, ErrShape
	}
	p := &SignSeams{make([]byte, 16*m), m, mode}
	for i := range m {
		for pass := range 4 {
			base := 128*i + 32*pass
			var word uint32
			for j, x := range a[base : base+32] {
				if x != -1 && x != 1 {
					return nil, ErrShape
				}
				word |= uint32((x+1)>>1) << uint(j)
			}
			binary.LittleEndian.PutUint32(p.data[4*(pass*m+i):], seamRanks(word))
		}
	}
	return p, nil
}

// A shared boundary joins A[127] to B[0], and C[63] to D[0].
// The second table of each pair is translated by a constant. Opposite
// translations in E preserve every five-term sum exactly.
func makeSeams(w []uint32, b []int8, col int, shared bool) [5]int {
	var starts [5]int
	var fix uint64
	base := 0
	for g, bits := range seamWidths {
		var edge uint64
		boundary := shared && (g == 1 || g == 3)
		if boundary {
			base--
			edge = roundEntry(w, base)
		}
		starts[g] = base
		signsTable(w[2*base:], b, signsPass{col: col, groups: 1, width: bits})
		size := 1 << bits
		if boundary || shared && g == 4 {
			shift := fix
			if boundary {
				shift = roundAdd(edge, tritMinus(roundEntry(w, base)), false)
				fix = roundAdd(fix, tritMinus(shift), false)
			}
			for i := base; i < base+size; i++ {
				putRoundEntry(w, i, roundAdd(roundEntry(w, i), shift, false))
			}
		}
		col += bits
		base += size
	}
	return starts
}

func (p *SignSeams) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeSeams(dst, b, w) {
		return nil
	}
	tmp := dst[2*p.m:]
	for pass := range 4 {
		starts := makeSeams(w, b, 32*pass, p.mode >= seamShared)
		for i := range p.m {
			var sum uint64
			if pass != 0 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			x := binary.LittleEndian.Uint32(p.data[4*(pass*p.m+i):]) ^ 0xfc0fc07f
			for j, bits := range seamWidths {
				addr := starts[j] + int(x&((1<<bits)-1))
				sum = roundAdd(sum, roundEntry(w, addr), false)
				x >>= bits
			}
			if pass < 3 {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			} else {
				projectStore(dst[4*i:], sum)
			}
		}
	}
	return nil
}
