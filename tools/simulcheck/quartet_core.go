package main

// The code uses Euclidean quotients for negative inputs too. All four
// layouts have |Z| < 2^26 for a ternary dot of length at most 1152.
const (
	quad25          = 25
	quad32          = 32
	quad129         = 129
	quad145         = 145
	quadUnit uint64 = (1<<60 - 1) / 31
)

type quadDigits [4]int

func (d quadDigits) primary(layout int) int {
	if layout == quad32 || layout == quad25 {
		return d[0] + layout*(d[1]+layout*(d[2]+layout*d[3]))
	}
	return d[0] + layout*(d[1]+10*(d[2]+10*d[3]))
}

// Three independent quotients. Offsets are multiples of the divisor,
// large enough to keep the dividends positive even for a repaired dot.
func quadQuotients(layout, z int) quadDigits {
	switch layout {
	case quad32:
		return quadDigits{z, z >> 5, z >> 10, z >> 15}
	case quad25:
		return quadDigits{z, (z+25*(1<<22))/25 - (1 << 22), (z+625*(1<<17))/625 - (1 << 17), (z+15625*(1<<13))/15625 - (1 << 13)}
	case quad129:
		return quadDigits{z, (z+129*(1<<20))/129 - (1 << 20), (z+1290*(1<<16))/1290 - (1 << 16), (z+12900*(1<<13))/12900 - (1 << 13)}
	case quad145:
		return quadDigits{z, (z+145*(1<<20))/145 - (1 << 20), (z+1450*(1<<16))/1450 - (1 << 16), (z+14500*(1<<13))/14500 - (1 << 13)}
	default:
		panic("bad quartet radix")
	}
}

// For b=25 or 32, subtract the packed true linear form from the
// packed observed quotients. The result holds the three carries of
// each quartet in 5-bit fields, with no separation between quartets.
func (d quadDigits) narrow(b int) uint64 {
	return uint64(d[1] + (b+32)*d[2] + (b*b+32*b+1024)*d[3])
}

func (d quadDigits) wide() (uint64, uint64) {
	return uint64(d[1] + 10*d[2] + 100*d[3]), uint64(d[2] + 266*d[3])
}

func quadDifference(q *[4]quadDigits, aux uint64) uint64 {
	d := -aux
	for i, v := range q {
		d += uint64(v[1]+32*v[2]+1024*v[3]) << (15 * i)
	}
	return d
}

// After adding four to each field, all twelve carries must fit in
// three bits. With support <=892 even the largest provisional digit
// (131) then excludes every alternative spaced 1024 away.
func quadSmall32(d uint64, peak int) bool {
	return peak <= 892 && (d+4*quadUnit)&(24*quadUnit) == 0
}

func quadRead32(v quadDigits, d uint64) quadDigits {
	a, c, e := int(d&7)-4, int((d>>5)&7)-4, int((d>>10)&7)-4
	return quadDigits{v[0]&31 + 32*a, v[1]&31 + 32*c - a, v[2]&31 + 32*e - c, v[3] - e}
}

func quadFixed(q *[16]quadDigits, low uint64, high [4]uint64, b int, out *[16]quadDigits) {
	lo := uint64(0x8888888888888888) - low
	for i, h := range high {
		high[i] = 0x8080808080808080 - h
	}
	for i, v := range q {
		lo += uint64(v[1]) << (4 * i)
		high[i/4] += uint64(v[2]+256*v[3]) << (16 * (i % 4))
	}
	for i, v := range q {
		a := int((lo>>(4*i))&15) - 8
		pair := high[i/4] >> (16 * (i % 4))
		c, e := int(pair&255)-128, int((pair>>8)&255)-128
		out[i] = quadDigits{v[0] - b*(v[1]-a), v[1] - 10*(v[2]-c) - a, v[2] - 10*(v[3]-e) - c, v[3] - e}
	}
}
