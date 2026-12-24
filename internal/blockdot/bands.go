package blockdot

import (
	"math"
	"unsafe"

	"fmatrix/bands"
)

// BandCost is a fixed, approximate price in dispatched ARM instructions.
// Starting a band has a modeled cost. The gather and row slopes come
// from the loop bodies. Empty rows and tail effects are not modeled.
func BandCost(signed bool) bands.Cost {
	if signed {
		return bands.Cost{Width: Width, Open: 128, Gather: 147, Cell: 77}
	}
	return bands.Cost{Width: Width, Open: 128, Gather: 114, Cell: 78}
}

// Bands holds consecutive rows with one packed column map per band.
type Bands struct {
	m, k, at, peak, count, shared, stored int
	signed                                bool
	tags, words                           []uint32
	raw                                   []int8
}

func (a *Bands) Bytes() int   { return 4*(len(a.tags)+len(a.words)) + len(a.raw) }
func (a *Bands) WorkLen() int { return 32 * a.peak }
func (a *Bands) Count() int   { return a.count }
func (a *Bands) Shared() int  { return a.shared }
func (a *Bands) Stored() int  { return a.stored }

// PackBands chooses an ordered partition for height=0. Positive heights
// force regular groups of that size, truncated at the last row. Every band
// uses one common column order on both sides, preserving all dot products.
func PackBands(src []int8, m, k int, signed bool, height int) (*Bands, error) {
	if m <= 0 || m >= math.MaxInt32 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 ||
		height < 0 || m > (math.MaxInt-31)/(8+5*Width*((k+Width-1)/Width)) {
		return nil, ErrShape
	}
	marks := make([]int32, k)
	var plan []bands.Segment
	if height == 0 {
		var err error
		plan, _, err = bands.Partition(src, m, k, BandCost(signed))
		if err != nil {
			return nil, err
		}
	} else {
		height = min(height, m)
		plan = make([]bands.Segment, 1+(m-1)/height)
		for j := range plan {
			lo := j * height
			hi := min(lo+height, m)
			n := support(src[lo*k:hi*k], marks, int32(hi))
			plan[j] = bands.Segment{End: hi, Blocks: (n + Width - 1) / Width}
		}
		clear(marks)
	}
	a := &Bands{m: m, k: k, signed: signed, count: len(plan)}
	prev := 0
	for _, s := range plan {
		a.shared += s.Blocks
		a.stored += s.Blocks * (s.End - prev)
		a.peak = max(a.peak, s.Blocks)
		prev = s.End
	}
	a.tags = make([]uint32, 2*a.count+Width*a.shared)
	if a.stored == 0 {
		for i, s := range plan {
			a.tags[2*i] = uint32(s.End)
		}
		return a, nil
	}
	var bytes []int8
	var words []uint32
	if signed {
		a.words = make([]uint32, 8*a.stored+7)
		a.at = int((-uintptr(unsafe.Pointer(&a.words[0])) & 31) >> 2)
		words = a.words[a.at:]
	} else {
		a.raw = make([]int8, Width*a.stored+31)
		a.at = int(-uintptr(unsafe.Pointer(&a.raw[0])) & 31)
		bytes = a.raw[a.at:]
	}
	tmp := make([]int8, Width*a.peak)
	tags := a.tags
	prev = 0
	for _, s := range plan {
		tags[0], tags[1] = uint32(s.End), uint32(s.Blocks)
		w := s.Blocks * Width
		indices := tags[2 : 2+w]
		tags = tags[2+w:]
		if w > 0 {
			support(src[prev*k:s.End*k], marks, int32(s.End))
			n := 0
			for j, v := range marks {
				if v == int32(s.End) {
					indices[n] = uint32(j)
					n++
				}
			}
			clear(tmp[n:w])
			for i := prev; i < s.End; i++ {
				row := src[i*k : (i+1)*k]
				for j, p := range indices[:n] {
					tmp[j] = row[p]
				}
				if signed {
					if !packSigned(words[:w/8], tmp[:w]) {
						return nil, ErrSpan
					}
					words = words[w/8:]
				} else {
					copy(bytes[:w], tmp[:w])
					bytes = bytes[w:]
				}
			}
		}
		prev = s.End
	}
	return a, nil
}

func support(src []int8, marks []int32, tag int32) int {
	n := 0
	for len(src) > 0 {
		for j, v := range src[:len(marks)] {
			if v != 0 && marks[j] != tag {
				marks[j] = tag
				n++
			}
		}
		src = src[len(marks):]
	}
	return n
}

// Mul gathers each new right band into the same workspace. The sum of
// the right values for the -8 origin includes padding: packed left zeros
// use code 8, exactly cancelling every padded term in this correction.
func (a *Bands) Mul(dst []int32, x []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != a.m || len(x) != a.k || len(buf) < a.WorkLen() {
		return ErrShape
	}
	tags := a.tags
	i, at := 0, a.at
	for len(tags) > 0 {
		end, w := int(tags[0]), int(tags[1])
		indices := tags[2 : 2+w*Width]
		tags = tags[2+w*Width:]
		if w == 0 {
			clear(dst[i:end])
		} else {
			productBand(a, dst[i:end], x, buf[:32*w], indices, w, at)
			if a.signed {
				at += 8 * w * (end - i)
			} else {
				at += Width * w * (end - i)
			}
		}
		i = end
	}
	return nil
}

func portableBand(a *Bands, dst []int32, x []int8, buf, indices []uint32, w, at int) {
	clear(buf)
	var total int32
	for i, j := range indices {
		v := x[j]
		d := (i/8)*4 + (i&1)*2 + (i&4)/4
		buf[d] |= uint32(uint16(int16(v))) << uint((i&2)*8)
		total += int32(v)
	}
	for i := range dst {
		var sum int32
		if a.signed {
			sum = -8 * total
		}
		for j, v := range buf {
			var lo, hi int32
			if a.signed {
				val := a.words[at+j/4] >> uint(4*(j&3))
				lo, hi = int32(val&15), int32(val>>16&15)
			} else {
				p := at + (j/4)*8 + (j&1)*4 + (j&2)/2
				lo, hi = int32(a.raw[p]), int32(a.raw[p+2])
			}
			sum += lo*int32(int16(v)) + hi*int32(int16(v>>16))
		}
		dst[i] = sum
		if a.signed {
			at += 8 * w
		} else {
			at += Width * w
		}
	}
}
