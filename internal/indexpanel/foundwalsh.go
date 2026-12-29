//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// FoundWalshPlan uses a binary factorization of the observed dictionary.
// It knows neither the input generator nor the labels. If the two selected
// dictionaries do not admit the representation, keep the ordinary plan.
type FoundWalshPlan struct {
	m, k     int
	data     []byte
	ordinary *BitCutPlan
	scalar   bool
}

func (p *FoundWalshPlan) Bytes() int {
	if p.ordinary != nil {
		return p.ordinary.Bytes()
	}
	return len(p.data)
}
func (p *FoundWalshPlan) WorkLen4() int {
	if p.ordinary != nil {
		return p.ordinary.WorkLen4()
	}
	return 1024
}
func (p *FoundWalshPlan) Transformed() bool { return p != nil && len(p.data) > 0 }

type walshBits [8]uint32

func (v *walshBits) first() int {
	for j, y := range v {
		if y != 0 {
			return j*32 + bits.TrailingZeros32(y)
		}
	}
	return -1
}

type walshBasis struct {
	n     int
	rows  [8]walshBits
	pivot [8]int
}

// Add x to the binary column span. Label bits refer to residual
// columns, not the original input columns. A new residual vanishes
// on every old pivot, even if the pivot positions are unordered.
func (b *walshBasis) label(x walshBits) (byte, bool) {
	var v byte
	for j := 0; j < b.n; j++ {
		pos := b.pivot[j]
		if x[pos/32]>>(pos&31)&1 != 0 {
			for i := range x {
				x[i] ^= b.rows[j][i]
			}
			v |= 1 << j
		}
	}
	if first := x.first(); first >= 0 {
		if b.n == 8 {
			return 0, false
		}
		b.rows[b.n], b.pivot[b.n] = x, first
		v |= 1 << b.n
		b.n++
	}
	return v, true
}

const (
	walshHeader = 5
	walshRare   = 2
)

type walshEntry struct{ index, col byte }

type walshPart struct {
	keys                 [256]byte
	rank                 int
	full                 [128]walshEntry
	extra                [128 * walshRare]walshEntry
	dups                 [255]walshEntry
	nfull, nextra, ndups int
}

func (p *walshPart) discover(z []peelMask, k int) bool {
	var b walshBasis
	for col := range k {
		var x walshBits
		count := 0
		for i, w := range z {
			if w.bit(col) != 0 {
				x[i/32] |= 1 << (i & 31)
				count++
			}
		}
		if count <= walshRare {
			for count > 0 {
				i := x.first()
				p.extra[p.nextra] = walshEntry{byte(i), byte(col)}
				p.nextra++
				x[i/32] &^= 1 << (i & 31)
				count--
			}
			continue
		}
		label, ok := b.label(x)
		if !ok {
			return false
		}
		p.full[p.nfull] = walshEntry{label, byte(col)}
		p.nfull++
	}

	p.assignKeys(&b, len(z))
	return true
}

func (p *walshPart) assignKeys(b *walshBasis, count int) {
	// Reserve every occupied Walsh coordinate before reassigning any
	// duplicates. A spare slot is never the source of a later copy.
	p.rank = b.n
	var reserved, seen [256]bool
	for i := range count {
		var u byte
		for j := 0; j < b.n; j++ {
			u |= byte((b.rows[j][i/32]>>(i&31))&1) << j
		}
		p.keys[i] = u
		reserved[u] = true
	}
	slot := 0
	for i, code := range p.keys[:count] {
		if !seen[code] {
			seen[code] = true
			continue
		}
		for reserved[slot] {
			slot++
		}
		p.dups[p.ndups] = walshEntry{byte(slot), code}
		p.ndups++
		p.keys[i] = byte(slot)
		slot++
	}
	for i := 0; i < p.nextra; i++ {
		p.extra[i].index = p.keys[p.extra[i].index]
	}
}

func (p *walshPart) size() int { return walshHeader + 2*(p.nfull+p.nextra+p.ndups) }

func (p *walshPart) encode(dst []byte) {
	dst[0], dst[1], dst[2] = byte(p.rank), byte(p.nfull), byte(p.ndups)
	binary.LittleEndian.PutUint16(dst[3:], uint16(p.nextra))
	dst = dst[walshHeader:]
	for _, group := range [][]walshEntry{p.full[:p.nfull], p.dups[:p.ndups], p.extra[:p.nextra]} {
		for _, v := range group {
			dst[0], dst[1] = v.index, v.col
			dst = dst[2:]
		}
	}
}

// PackFoundWalsh tries two independent dictionaries selected by PackPeel.
// Up to two occurrences of a column per dictionary are stored explicitly.
// All other columns must lie in an at most eight-dimensional binary span.
func PackFoundWalsh(a []int8, m, k, start int) (*FoundWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := peelGroups(a, m, k, start, true, &groups)
	if err != nil {
		return nil, err
	}
	var parts [2]walshPart
	if n != 2 || !parts[0].discover(groups[0].terms, k) || !parts[1].discover(groups[1].terms, k) {
		ordinary, err := emitPeel(groups[:n], m, k)
		if err != nil {
			return nil, err
		}
		return &FoundWalshPlan{m: m, k: k, ordinary: ordinary}, nil
	}
	z := make([]byte, 2*m+parts[0].size()+parts[1].size())
	at := 2 * m
	for j := range parts {
		p := &parts[j]
		p.encode(z[at : at+p.size()])
		at += p.size()
		for i, key := range groups[j].code {
			z[2*i+j] = p.keys[key]
		}
	}
	return &FoundWalshPlan{m: m, k: k, data: z}, nil
}

// PackFoundDirect is a control for complete two-table experiments. It
// assigns the same addresses as the transform but stores ordinary bit
// masks at those addresses. Reject incomplete dictionaries rather than
// silently changing the pitch or paying for artificial padding.
func PackFoundDirect(a []int8, m, k, start int) (*BitCutPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := peelGroups(a, m, k, start, true, &groups)
	if err != nil || n != 2 {
		return nil, ErrShape
	}
	for j := range n {
		g := &groups[j]
		var p walshPart
		if len(g.terms) != 256 || !p.discover(g.terms, k) {
			return nil, ErrShape
		}
		terms := make([]peelMask, 256)
		for i, v := range g.terms {
			terms[p.keys[i]] = v
		}
		g.terms = terms
		for i, v := range g.code {
			g.code[i] = p.keys[v]
		}
	}
	p, err := emitPeel(groups[:2], m, k)
	if err != nil {
		return nil, err
	}
	if binary.LittleEndian.Uint16(p.data[1:]) != 256 || binary.LittleEndian.Uint16(p.data[3:]) != 512 {
		return nil, ErrShape
	}
	ids := p.data[len(p.data)-2*m:]
	for i := range m {
		if ids[2*i] != groups[0].code[i] || ids[2*i+1] != groups[1].code[i] {
			return nil, ErrShape
		}
	}
	return p, nil
}

// PackFoundScalar uses the same transform and reader, with Go instead
// of the A32 loop for the two lists of (address,column) additions.
func PackFoundScalar(a []int8, m, k, start int) (*FoundWalshPlan, error) {
	p, err := PackFoundWalsh(a, m, k, start)
	if err == nil {
		p.scalar = true
	}
	return p, err
}

func foundScatter(w []uint32, b []int8, z []byte, count int, scalar bool) []byte {
	if count == 0 {
		return z
	}
	if !scalar && foundScatterNative(w, b, z, count) {
		return z[2*count:]
	}
	for range count {
		gridIncrease(w, int(z[0]), codeInput(b, int(z[1]), false))
		z = z[2:]
	}
	return z
}

func foundTable(w []uint32, b []int8, z []byte, scalar bool) []byte {
	n, full, dups := 1<<z[0], int(z[1]), int(z[2])
	extra := int(binary.LittleEndian.Uint16(z[3:]))
	z = z[walshHeader:]
	clear(w[:2*n])
	z = foundScatter(w, b, z, full, scalar)
	if n > 1 {
		gridTransform(w, n)
	}
	// First copy the unmodified transform. Sparse additions can differ
	// on rows with the same coordinate, including the original owner.
	for range dups {
		putRoundEntry(w, int(z[0]), roundEntry(w, int(z[1])))
		z = z[2:]
	}
	return foundScatter(w, b, z, extra, scalar)
}

func (p *FoundWalshPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.ordinary != nil {
		return p.ordinary.Mul4(dst, b, w)
	}
	z := p.data[2*p.m:]
	z = foundTable(w[:512], b, z, p.scalar)
	foundTable(w[512:1024], b, z, p.scalar)
	return p.scan(dst, w)
}

func (p *FoundWalshPlan) scan(dst []int32, w []uint32) error {
	ids := p.data[:2*p.m]
	if gridScanNative(dst, ids, w) {
		return nil
	}
	for i := range p.m {
		x, y := int(ids[2*i]), int(ids[2*i+1])
		projectStore(dst[4*i:], roundAdd(roundEntry(w, x), roundEntry(w, 256+y), false))
	}
	return nil
}
