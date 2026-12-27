//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe)

package indexpanel

import "encoding/binary"

// Switch23Mode sets the charge for one interval of the same scan loop.
// Switch23One instead makes one choice for the entire input.
type Switch23Mode uint8

const (
	Switch23One Switch23Mode = iota
	Switch23DP32
	Switch23DP128
	Switch23DP512
)

const (
	runE     = iota // every row has two indices
	runP            // fixed triple, use a predicate for the last index
	runB            // optional extra word for each quartet
	runLimit = 1<<15 - 1
)

type Switch23Plan struct {
	m    int
	code []byte
}

// switch23Path receives a zero/one byte per quartet, using bit 7. Put the
// chosen loop in bits 0..1. During the forward pass the low six bits hold
// the three predecessors. Subtract the cheapest score at every step so
// that the largest finite score is bounded by the switch charge plus 99.
func switch23Path(path []byte, mode Switch23Mode) {
	if mode == Switch23One {
		t := 0
		for _, x := range path {
			t += int(x >> 7)
		}
		pick := byte(runE)
		if t > 0 {
			pick = runB
			if 16*t > 9*len(path) {
				pick = runP
			}
		}
		for i := range path {
			path[i] = path[i]&128 | pick
		}
		return
	}
	fee := [...]int{0, 32, 128, 512}[mode]
	var cost [3]int
	best := 0
	for i, x := range path {
		b := int(x >> 7)
		// cost[best] == 0. If staying ties with switching, stay.
		for j := range cost {
			from := j
			if cost[j] > fee {
				cost[j] = fee
				from = best
			}
			x |= byte(from) << (2 * j)
		}
		path[i] = x
		cost[runE] += 74
		// Even if leaving E costs fee+90, the normalized E score must
		// exceed fee so the next quartet cannot stay in an illegal loop.
		if b != 0 {
			cost[runE] = 2*fee + 100
		}
		cost[runP] += 90
		cost[runB] += 76 + 23*b
		best = 0
		if cost[1] < cost[best] {
			best = 1
		}
		if cost[2] < cost[best] {
			best = 2
		}
		offset := cost[best]
		for j := range cost {
			cost[j] -= offset
		}
	}
	for i := len(path) - 1; i >= 0; i-- {
		x := path[i]
		path[i] = x&128 | byte(best)
		best = int((x >> (2 * best)) & 3)
	}
}

// A header counts quartets and extra words, so the caller can skip ahead
// without reading B's flags a second time. Runs longer than 32767 quartets
// use multiple headers with the same mode. These are continuations, not
// extra mode changes in the score.
func switch23Header(path []byte) (kind byte, n, extra int) {
	kind = path[0] & 3
	for n < len(path) && n < runLimit && path[n]&3 == kind {
		extra += int(path[n] >> 7)
		n++
	}
	if kind == runP {
		extra = n
	}
	return
}

func encodeSwitch23(raw [][3]byte, path []byte) []byte {
	size := 3 * (len(raw) % 4)
	for i := 0; i < len(path); {
		_, n, w := switch23Header(path[i:])
		size += 4 + n*8 + w*4
		i += n
	}
	code := make([]byte, size)
	at := 0
	for i := 0; i < len(path); {
		kind, n, w := switch23Header(path[i:])
		binary.LittleEndian.PutUint32(code[at:], uint32(kind)|uint32(n)<<2|uint32(w)<<17)
		at += 4
		end := i + n
		for ; i < end; i++ {
			q := raw[4*i : 4*i+4]
			if kind == runP {
				for _, r := range q {
					copy(code[at:], r[:])
					at += 3
				}
				continue
			}
			for _, r := range q {
				code[at], code[at+1] = r[0], r[1]
				at += 2
			}
			if path[i]&128 != 0 {
				code[at-8] |= 128
				for _, r := range q {
					code[at] = r[2]
					at++
				}
			}
		}
	}
	for _, r := range raw[4*len(path):] {
		copy(code[at:], r[:])
		at += 3
	}
	return code
}

// PackSwitch23 scans the dense input once and retains only the encoded
// sequence. Neither the per-quartet decisions nor the temporary triples
// are needed when multiplying by a new right-hand side.
func PackSwitch23(a []int8, m, k int, mode Switch23Mode) (*Switch23Plan, error) {
	if k != 128 || m < 1 || len(a)%128 != 0 || len(a)/128 != m || mode > Switch23DP512 {
		return nil, ErrShape
	}
	raw := make([][3]byte, m)
	path := make([]byte, m/4)
	for i := range raw {
		r, ok := read23(a[i*128 : i*128+128])
		if !ok {
			return nil, ErrShape
		}
		raw[i] = r
		if r[2] != 0 && i/4 < len(path) {
			path[i/4] = 128
		}
	}
	switch23Path(path, mode)
	return &Switch23Plan{m: m, code: encodeSwitch23(raw, path)}, nil
}

func (p *Switch23Plan) Bytes() int  { return len(p.code) }
func (*Switch23Plan) WorkLen4() int { return 0 }

// Mul4 consumes an aligned stream with a four-byte header per interval.
// A short tail has no header. The three complete-quartet formats are the
// very same ones used by PackRows23, including the portable fallback.
func (p *Switch23Plan) Mul4(dst []int32, b []int8, _ []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 {
		return ErrShape
	}
	code := p.code
	for len(dst) >= 16 {
		h := binary.LittleEndian.Uint32(code)
		n := int(h >> 2 & runLimit)
		used := 4 + 8*n + 4*int(h>>17)
		run := Rows23Plan{m: 4 * n, mode: Rows23Pred, width: 3, code: code[4:used]}
		switch h & 3 {
		case runE:
			run.mode, run.width = Rows23ELL, 2
		case runB:
			run.mode = Rows23Block
		}
		out := dst[:16*n]
		if run.rows23Native(out, b) == 0 {
			if err := run.rows23Rest(out, b, 0); err != nil {
				return err
			}
		}
		code = code[used:]
		dst = dst[16*n:]
	}
	for len(dst) > 0 {
		pickSum(dst, b, int(code[0]), int(code[1]), int(code[2]))
		dst = dst[4:]
		code = code[3:]
	}
	return nil
}
