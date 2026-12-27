//go:build !armprobe || (cutsprobe && pitchprobe && radiiprobe)

package indexpanel

import "math/bits"

// RadiusMode chooses target line numbers and a rule for finding the
// center of the actual support of each group of eight columns.
type RadiusMode uint8

const (
	RadiusZero RadiusMode = iota
	RadiusStep
	RadiusCode
	RadiusFit  // minimum covering radius, then mean distance
	RadiusVote // minimum mean distance
	RadiusBox  // same center as Fit, different eight target lines
)

// The first 16 bytes are the XOR masks, one per group. All modes,
// including the static controls, use exactly the same inner loop.
type RadiusPlan struct {
	m    int
	data []byte
}

var boxColors = [8]byte{0, 1, 6, 7, 56, 57, 62, 63}

// Counts fit in int: any valid matrix has at most MaxInt/128 rows.
// Total weighted distance is at most six times the number of rows.
func radiusCenter(hist *[64]int, vote bool) byte {
	if vote {
		var count [6]int
		var n int
		for line, f := range hist {
			n += f
			for bit := range 6 {
				count[bit] += f * ((line >> bit) & 1)
			}
		}
		var x byte
		for bit, v := range count {
			if 2*v > n {
				x |= 1 << bit
			}
		}
		return x
	}
	best, radius, sum := 0, 7, 0
	for x := range 64 {
		r, s := 0, 0
		for line, f := range hist {
			if f == 0 {
				continue
			}
			h := bits.OnesCount8(byte(line ^ x))
			r = max(r, h)
			s += f * h
		}
		if r < radius || (r == radius && s < sum) {
			best, radius, sum = x, r, s
		}
	}
	return byte(best)
}

// PackRadii changes only the six high bits of each packed input byte.
// Four distinct subset sums continue to share each 32-byte line.
func PackRadii(a []int8, m, k int, mode RadiusMode) (*RadiusPlan, error) {
	if k != 128 || m <= 0 || len(a)%128 != 0 || len(a)/128 != m || mode > RadiusBox {
		return nil, ErrShape
	}
	p := &RadiusPlan{m: m, data: make([]byte, 16+16*m)}
	rows := p.data[16:]
	for i := range m {
		for j, b := range a[i*128 : i*128+128] {
			if uint8(b) > 1 {
				return nil, ErrShape
			}
			rows[i*16+j/8] |= byte(b) << (j & 7)
		}
	}
	for g := range 16 {
		var center, target byte
		switch mode {
		case RadiusZero:
		case RadiusStep:
			target = byte(g >> 1)
		case RadiusCode:
			target = lineColors[LayoutCode][g>>1]
		default:
			var hist [64]int
			for j := g; j < len(rows); j += 16 {
				hist[rows[j]>>2]++
			}
			center = radiusCenter(&hist, mode == RadiusVote)
			if mode == RadiusBox {
				target = boxColors[g>>1]
			} else {
				target = lineColors[LayoutCode][g>>1]
			}
		}
		p.data[g] = (center ^ target) << 2
	}
	for j := range rows {
		rows[j] ^= p.data[j&15]
	}
	return p, nil
}

func (p *RadiusPlan) Bytes() int  { return len(p.data) }
func (*RadiusPlan) WorkLen4() int { return 2 * 16 * 256 }

// Masks returns a copy of the sixteen byte-index XOR constants.
func (p *RadiusPlan) Masks() [16]byte { return [16]byte(p.data) }

func (p *RadiusPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	for g := range 16 {
		var terms [8]uint64
		for j := range 8 {
			terms[j] = codeInput(b, 8*g+j, false)
		}
		permutedBlock(w[g*512:g*512+512], int(p.data[g]), &terms)
	}
	rows := p.data[16:]
	if cutLUTNative(dst, w, rows, 8) {
		return nil
	}
	for i := range p.m {
		var sum uint64
		for g, key := range rows[i*16 : i*16+16] {
			sum = roundAdd(sum, roundEntry(w, 256*g+int(key)), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
