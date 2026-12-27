package main

import (
	"bytes"
	"encoding/binary"
	"math/big"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Ordered removal from a shrinking array followed by a binary stack
// coder. The caller knows the number n of distinct labels, 0..n-1.
// Only the proof test uses big integers. Every intermediate integer
// in the codec fits in 32 bits, even at 65535 labels.
const streamScale uint32 = 1 << 28

// L[0]=1, L[n]=n*min(L[n-1],floor(P/n)). Up to n=11 this is n!.
// From n=12 on, floor(P/n) <= L[n-1]. In particular L[n] need
// not be a power of two. No table indexed by the whole input is
// required when decoding.
func streamLower(n uint32) uint32 {
	if n <= 11 {
		return [...]uint32{1, 1, 2, 6, 24, 120, 720, 5040, 40320, 362880, 3628800, 39916800}[n]
	}
	return n * (streamScale / n)
}

// The first bit in the stream is bit 7 of byte 0. The header and
// each subsequent chunk are transmitted most significant bit first.
func streamWrite(buf []byte, at int, v uint32, width int) int {
	for width > 0 {
		width--
		buf[at>>3] |= byte((v>>width)&1) << (7 - (at & 7))
		at++
	}
	return at
}

// The encoder is free to allocate when packing the immutable order.
// During the first pass, slot and at are inverse permutations on the
// live prefix. The removed label is marked outside the new prefix.
func streamPack(order []uint16) ([]byte, int, bool) {
	n := len(order)
	if n > 65535 {
		return nil, 0, false
	}
	slot, at := make([]uint16, n), make([]uint16, n)
	for i := range slot {
		slot[i], at[i] = uint16(i), uint16(i)
	}
	digit := make([]uint16, n)
	for t, id := range order {
		left := n - t
		if int(id) >= n || int(at[id]) >= left {
			return nil, 0, false
		}
		z := at[id]
		digit[left-1] = z
		last := slot[left-1]
		slot[z], at[last] = last, z
		at[id] = uint16(left - 1)
	}

	// Push the low bits of the old state, then append a digit of
	// radix r. One digit emits at most 16 bits: before shifting
	// state < 2P, and u >= 4096 whenever a shift is needed.
	width := make([]byte, n)
	header := bits.Len32(streamLower(uint32(n)) - 1)
	total, state := header, uint32(1)
	for i, d := range digit {
		r := uint32(i + 1)
		u := min(streamLower(r-1), streamScale/r)
		old := state
		for state >= 2*u {
			state >>= 1
			width[i]++
		}
		total += int(width[i])
		digit[i] = uint16(old) // only the low width[i] bits are needed
		state = state*r + uint32(d)
		if state < streamLower(r) || state >= 2*streamLower(r) || width[i] > 16 {
			panic("permutation stream normalization")
		}
	}
	buf := make([]byte, (total+7)/8)
	pos := streamWrite(buf, 0, state-streamLower(uint32(n)), header)
	// Last digit first, with the last pushed bit first within it.
	for i := n - 1; i >= 0; i-- {
		pos = streamWrite(buf, pos, uint32(digit[i]), int(width[i]))
	}
	return buf, pos, true
}

type streamBits struct {
	buf []byte
	pos int
}

func (s *streamBits) pull(n int) (uint32, bool) {
	var v uint32
	for ; n > 0; n-- {
		if s.pos>>3 >= len(s.buf) {
			return 0, false
		}
		v = v<<1 | uint32((s.buf[s.pos>>3]>>(7-(s.pos&7)))&1)
		s.pos++
	}
	return v, true
}

// Feed a four-coordinate output once per removed label. The live
// uint16 palette is reversed in the unwritten tail of dst. This is
// byte-addressed to make all host endianness and alignment explicit.
// The palette need never be copied out, even for the final row.
// Returns bits consumed, excluding the zero padding of the last byte.
// Trailing padding up to a fixed-width record is allowed.
func streamOutput(buf []byte, n int, dst []byte, value func(uint16) [4]int32) (int, bool) {
	if n < 0 || n > 65535 || len(dst) != 16*n {
		return 0, false
	}
	reader := streamBits{buf: buf}
	limit := streamLower(uint32(n))
	head, ok := reader.pull(bits.Len32(limit - 1))
	if !ok || head >= limit {
		return 0, false
	}
	state := head + limit
	for j := 0; j < n; j++ {
		binary.LittleEndian.PutUint16(dst[len(dst)-2*(j+1):], uint16(j))
	}
	for left := n; left > 0; left-- {
		r := uint32(left)
		quotient := state / r
		j := int(state - quotient*r)
		state = quotient
		prev := streamLower(r - 1)
		// Restore the old state. The bit length gives a safe first
		// refill. At most one further bit can be necessary.
		width := max(0, bits.Len32(prev)-bits.Len32(state))
		v, ok := reader.pull(width)
		if !ok {
			return 0, false
		}
		state = state<<width | v
		if state < prev {
			bit, ok := reader.pull(1)
			if !ok {
				return 0, false
			}
			state = state<<1 | bit
		}
		if state < prev || state >= 2*prev {
			return 0, false
		}

		// Retire the last slot before writing any output bytes.
		p := len(dst) - 2*(j+1)
		last := len(dst) - 2*left
		id := binary.LittleEndian.Uint16(dst[p:])
		if p != last {
			binary.LittleEndian.PutUint16(dst[p:], binary.LittleEndian.Uint16(dst[last:]))
		}
		offset := 16 * (n - left)
		if offset > last || offset+16 > last+2 {
			panic("live palette overlaps completed output")
		}
		for k, x := range value(id) {
			binary.LittleEndian.PutUint32(dst[offset+4*k:], uint32(x))
		}
	}
	return reader.pos, state == 1
}

// For r>11 write S_r=r*floor(S_{r-1}/2^e_r)+d_r. Then
//
//	2^e_r <= r*S_{r-1}/(S_r-r+1).
//
// Multiplication cancels successive states. S_11 < 2*11!.
// In 2^(28+sum e_r) the extra factors are P/L_N and
// product_r 1/(1-(r-1)/S_r). Each denominator is at least
// 1-(N-1)/(P-N+1). Product(1-e_i) >= 1-sum e_i, so the sum
// below gives a rational upper bound without evaluating logarithms.
func TestStreamBitBound(t *testing.T) {
	const n = 3840
	const target = 40190
	den := int64(streamScale) - n + 1
	lost := int64(n-10) * (n - 1) // r=12..n plus the final state
	if den <= lost || streamLower(n) != 268435200 {
		t.Fatal(den, lost, streamLower(n))
	}
	fact := new(big.Int).MulRange(1, n)
	if new(big.Int).Sub(fact, big.NewInt(1)).BitLen() != target {
		t.Fatal("information bound")
	}
	// 2^length < 2*N!*den/(den-lost) < 2^(target+1).
	// An integral length therefore never exceeds target.
	upper := new(big.Int).Mul(fact, big.NewInt(2*den))
	next := new(big.Int).Lsh(big.NewInt(den-lost), target+1)
	if upper.Cmp(next) >= 0 || (target+7)/8 != 5024 {
		t.Fatal("upper bound")
	}
	// Natural subset order on each side, but any six omitted 4-sets.
	choices := new(big.Int).Binomial(70, 6)
	all := new(big.Int).Mul(fact, choices)
	if choices.Int64() != 131115985 || new(big.Int).Sub(all, big.NewInt(1)).BitLen() != target+27 ||
		(target+27+7)/8 != 5028 {
		t.Fatal("information bound including the six omissions")
	}
	t.Log("permutation bits", target, "bytes", (target+7)/8, "den", den, "lost", lost)
}

func streamLabel(id uint16) [4]int32 {
	return [4]int32{int32(id), -int32(id), int32(id) * 8191, ^int32(id)}
}

func checkStreamOrder(t *testing.T, order []uint16, value func(uint16) [4]int32) int {
	t.Helper()
	buf, length, ok := streamPack(order)
	if !ok || len(buf) != (length+7)/8 {
		t.Fatal("pack", len(order), length, ok)
	}
	if len(order) == 3840 {
		if length > 40190 {
			t.Fatal("excess bits", length)
		}
		buf = append(buf, make([]byte, 5024-len(buf))...)
	}
	// Deliberately misalign the destination in both directions.
	out := bytes.Repeat([]byte{0xad}, 16*len(order)+2)
	dst := out[1 : len(out)-1]
	used, ok := streamOutput(buf, len(order), dst, value)
	if !ok || used != length || out[0] != 0xad || out[len(out)-1] != 0xad {
		t.Fatal("decode", len(order), length, used, ok)
	}
	for i, id := range order {
		for j, want := range value(id) {
			if got := int32(binary.LittleEndian.Uint32(dst[16*i+4*j:])); got != want {
				t.Fatal("wrong output", len(order), i, j, id, got, want)
			}
		}
	}
	return length
}

func TestStreamSmall(t *testing.T) {
	for n := 0; n <= 8; n++ {
		order := make([]uint16, n)
		for i := range order {
			order[i] = uint16(i)
		}
		seen := make(map[string]bool)
		var recur func(int)
		recur = func(i int) {
			if i == n {
				checkStreamOrder(t, order, streamLabel)
				buf, _, _ := streamPack(order)
				key := string(buf)
				if seen[key] {
					t.Fatal("collision", order)
				}
				seen[key] = true
				return
			}
			for j := i; j < n; j++ {
				order[i], order[j] = order[j], order[i]
				recur(i + 1)
				order[i], order[j] = order[j], order[i]
			}
		}
		recur(0)
		if uint32(len(seen)) != streamLower(uint32(n)) {
			t.Fatal(n, len(seen))
		}
	}
}

func TestStreamVectors(t *testing.T) {
	// Ascending orders, including the first normalization at n=12.
	for _, tc := range []struct {
		n, bits int
		want    []byte
	}{
		{1, 0, nil},
		{4, 5, []byte{0x80}},
		{11, 26, []byte{0x98, 0x31, 0x2c, 0x40}},
		{12, 29, []byte{0xc8, 0xbe, 0xdd, 0x48}},
		{13, 33, []byte{0x73, 0x25, 0xd3, 0xb1, 0x80}},
		{15, 41, []byte{0x30, 0x77, 0x32, 0x8f, 0x43, 0x80}},
	} {
		order := make([]uint16, tc.n)
		for i := range order {
			order[i] = uint16(i)
		}
		buf, n, ok := streamPack(order)
		if !ok || n != tc.bits || !bytes.Equal(buf, tc.want) {
			t.Fatal(tc.n, n, buf)
		}
		checkStreamOrder(t, order, streamLabel)
		if len(buf) > 0 {
			if _, ok := streamOutput(buf[:len(buf)-1], tc.n, make([]byte, 16*tc.n), streamLabel); ok {
				t.Fatal("accepted truncated record", tc.n)
			}
		}
	}
	for _, invalid := range [][]uint16{{0, 0}, {2, 0}, {0, 1, 1}, make([]uint16, 65536)} {
		if _, _, ok := streamPack(invalid); ok {
			t.Fatal("accepted non-permutation", len(invalid))
		}
	}
	if _, ok := streamOutput([]byte{0xf8}, 4, make([]byte, 64), streamLabel); ok {
		t.Fatal("out-of-range leading state")
	}
}

func TestStreamTail(t *testing.T) {
	rng := rand.New(rand.NewPCG(1769, 1777))
	for _, n := range []int{16, 255, 256, 257, 3840, 32767, 65535} {
		order := make([]uint16, n)
		for i := range order {
			order[i] = uint16(i)
		}
		asc := checkStreamOrder(t, order, streamLabel)
		slices.Reverse(order)
		desc := checkStreamOrder(t, order, streamLabel)
		rng.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
		mixed := checkStreamOrder(t, order, streamLabel)
		if n == 3840 && (asc != 40190 || desc != 40190) {
			t.Fatal("expected upper-bound examples", asc, desc)
		}
		t.Log("labels, ascending, descending, shuffled bits", n, asc, desc, mixed)
	}
}

// Bits of the index are high colour bits in increasing payload order.
// The four characters of the result name ranks in physical slot order.
var streamColorRanks = [...]string{
	"0123", "0213", "0132", "0312", "2103", "1032", "3120", "1302",
	"1023", "3201", "1203", "2130", "0231", "0321", "1320", "2310",
}

// The output bits here are in physical slot order, not rank order.
func streamColorHigh(v [4]byte) byte {
	a, b, c, d := v[0], v[1], v[2], v[3]
	var h byte
	if b > c {
		h |= 1
	}
	if c > d {
		h |= 2
	}
	if b > d {
		h |= 4
	}
	if (a > c) != (a > b) {
		h |= 8
	}
	return h
}

func TestStreamColorOrder(t *testing.T) {
	for mask, order := range streamColorRanks {
		var v [4]byte
		var used, high byte
		for s := range v {
			rank := order[s] - '0'
			used |= 1 << rank
			v[s] = [...]byte{1, 67, 172, 247}[rank]
			high |= byte(mask>>rank&1) << s
		}
		if used != 15 || streamColorHigh(v) != high {
			t.Fatal(mask, order, v, high)
		}
	}
}

// A label is a left column i, a two-bit slot s and a high digit h.
// h=0..13 selects right 4*h+s. h=14 selects a coloured edge.
// Compare the actual 3840 rows of colorgraph_test.go against a
// decoder with just 256 static bytes in addition to its order.
func TestStreamFourColumns(t *testing.T) {
	g := newColorGraph(t)
	payload := func(e colorGraphRow) byte {
		return byte(e.right-64) | byte((e.color-120)&3)<<6
	}
	var packed [64][4]byte
	var edges [64][]colorGraphRow
	for _, e := range g.rows {
		if e.color >= 0 {
			edges[e.left] = append(edges[e.left], e)
		}
	}
	for i, group := range edges {
		if len(group) != 4 {
			t.Fatal(i, len(group))
		}
		slices.SortFunc(group, func(x, y colorGraphRow) int { return int(payload(x)) - int(payload(y)) })
		mask := 0
		for r, e := range group {
			if r > 0 && payload(e) == payload(group[r-1]) {
				t.Fatal("duplicate payload", i, r)
			}
			mask |= ((e.color - 120) >> 2) << r
		}
		for s := range packed[i] {
			packed[i][s] = payload(group[streamColorRanks[mask][s]-'0'])
		}
	}
	// The decoder never consults these encoder-side source row numbers.
	input := make([]int, len(g.rows))
	for j := range input {
		input[j] = j
	}
	label := func(e colorGraphRow) uint16 {
		j := e.right - 64
		h, s := j>>2, j&3
		if e.color >= 0 {
			h, s = 14, slices.Index(packed[e.left][:], payload(e))
			if s < 0 {
				t.Fatal("missing edge", e)
			}
		}
		return uint16(h<<8 | s<<6 | e.left)
	}
	rng := rand.New(rand.NewPCG(1783, 1787))
	var right [128][4]int8
	row := func(id uint16) [4]int32 {
		i, s, h := int(id&63), int(id>>6&3), int(id>>8)
		j, color := 64+4*h+s, -1
		if h == 14 {
			v := packed[i]
			j = 64 + int(v[s]&63)
			color = 120 + int(v[s]>>6) + 4*int(streamColorHigh(v)>>s&1)
		}
		var z [4]int32
		for c := range z {
			z[c] = int32(right[i][c]) + int32(right[j][c])
			if color >= 0 {
				z[c] += int32(right[color][c])
			}
		}
		return z
	}
	for pass := 0; pass < 9; pass++ {
		if pass > 0 {
			rng.Shuffle(len(input), func(i, j int) { input[i], input[j] = input[j], input[i] })
		}
		for j := range right {
			right[j] = [4]int8{-128, 127, int8(rng.Uint32()), int8(rng.Uint32())}
		}
		order := make([]uint16, len(input))
		for i, j := range input {
			order[i] = label(g.rows[j])
		}
		buf, nbits, ok := streamPack(order)
		if !ok || nbits > 40190 {
			t.Fatal(pass, "pack", nbits, ok)
		}
		dst := make([]byte, 16*len(order))
		used, ok := streamOutput(buf, len(order), dst, row)
		if !ok || used != nbits {
			t.Fatal(pass, "output", used, ok)
		}
		for i, j := range input {
			e := g.rows[j]
			for c := 0; c < 4; c++ {
				want := int32(right[e.left][c]) + int32(right[e.right][c])
				if e.color >= 0 {
					want += int32(right[e.color][c])
				}
				if got := int32(binary.LittleEndian.Uint32(dst[16*i+4*c:])); got != want {
					t.Fatal(pass, i, j, e, c, got, want)
				}
			}
		}
	}
}
