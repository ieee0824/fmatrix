package main

import "math"

// A second representation for exactly the same recentered observations.
// Store sixteen pairs in seven words. Each biased field occupies seven
// bits and cannot reach 127. Reserve 127,127 for a rejected group.
const (
	reTinyBias = 62
	reTinyInit = reTinyBias | (reTinyBias << 7)
	reTinyBad  = 1<<14 - 1
)

func reTinyWords(groups int) int {
	return groups/16*7 + ((groups%16)*14+31)/32
}

// Scalar storage control. On the first section no earlier group can be
// read; reTinyWrite preserves any adjacent fields sharing the same word.
func reTinyAdvance(tags, raw []float32, start int, v prefixRule, first, last bool) {
	h := len(raw) / 2
	for i := range h {
		tag := uint16(reTinyInit)
		if !first {
			tag = reTinyRead(tags, start+i)
		}
		z, ok := twistRead(raw[i], raw[h+i])
		if last {
			state := reTinyFinal(z, tag, ok, v)
			raw[i] = math.Float32frombits(uint32(state[0]))
			raw[h+i] = math.Float32frombits(uint32(state[1]))
		} else {
			next, t := reTinyStep(z, tag, ok, v)
			reTinyWrite(tags, start+i, t)
			raw[i] = float32(next[0]) * scaledUnit
			raw[h+i] = float32(next[1]) * scaledUnit
		}
	}
}

func reTinyRead(words []float32, j int) uint16 {
	i := (j/16)*7 + (j%16)*14/32
	offset := ((j % 16) * 14) % 32
	u := math.Float32bits(words[i]) >> offset
	if offset > 18 {
		u |= math.Float32bits(words[i+1]) << (32 - offset)
	}
	return uint16(u & reTinyBad)
}
func reTinyWrite(words []float32, j int, code uint16) {
	i := (j/16)*7 + (j%16)*14/32
	offset := ((j % 16) * 14) % 32
	u := math.Float32bits(words[i]) &^ (reTinyBad << offset)
	words[i] = math.Float32frombits(u | (uint32(code) << offset))
	if offset > 18 {
		hi := math.Float32bits(words[i+1]) &^ (uint32(reTinyBad) >> (32 - offset))
		words[i+1] = math.Float32frombits(hi | (uint32(code) >> (32 - offset)))
	}
}

func reTinyStep(z twistCode, tag uint16, ok bool, v prefixRule) (twistCode, uint16) {
	if !ok || tag == reTinyBad || !v.accepts(z) {
		return twistCode{}, reTinyBad
	}
	a := (z[0] + reHalf) >> reShift
	b := (z[1] + reHalf) >> reShift
	tag = uint16(int32(tag) + a + (b << 7))
	return twistCode{z[0] - (a << reShift), z[1] - (b << reShift)}, tag
}

func reTinyFinal(z twistCode, tag uint16, ok bool, v prefixRule) prefixState {
	if tag == reTinyBad {
		return prefixState{prefixBad, 0}
	}
	lo := tag&127 + (reBias - reTinyBias)
	hi := tag>>7 + (reBias - reTinyBias)
	return reFinal(z, lo|(hi<<8), ok, v)
}
