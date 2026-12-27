//go:build !armprobe || usedprobe

package indexpanel

// Encode eight base-25 digits known to contain a zero. Partition by
// the first zero, with digits before it drawn from 1..24.
const (
	arcBase25 = uint64(152587890625) // 25^8
	arcLow33  = uint64(1)<<33 - 1
	arcLow61  = uint64(1)<<61 - 1
)

func arcDigits(x []byte, positive bool) uint64 {
	var v uint64
	for i := len(x) - 1; i >= 0; i-- {
		if positive {
			v = 24*v + uint64(x[i]-1)
		} else {
			v = 25*v + uint64(x[i])
		}
	}
	return v
}

func arcPutDigits(x []byte, v uint64, positive bool) {
	for i := range x {
		if positive {
			x[i] = byte(v%24) + 1
			v /= 24
		} else {
			x[i] = byte(v % 25)
			v /= 25
		}
	}
}

func arcZero(x []byte) uint64 {
	var base uint64
	before, after := uint64(1), arcBase25/25
	for i, d := range x {
		if d == 0 {
			return base + arcDigits(x[:i], true) + before*arcDigits(x[i+1:], false)
		}
		base += before * after
		before *= 24
		after /= 25
	}
	panic("missing arc origin")
}

func arcPutZero(x []byte, rank uint64) {
	before, after := uint64(1), arcBase25/25
	for i := range x {
		n := before * after
		if rank < n {
			arcPutDigits(x[:i], rank%before, true)
			x[i] = 0
			arcPutDigits(x[i+1:], rank/before, false)
			return
		}
		rank -= n
		before *= 24
		after /= 25
	}
	panic("invalid arc rank")
}

func arcPair(x *[16]byte) (uint64, uint64) {
	for _, d := range x[:8] {
		if d == 0 {
			return arcZero(x[:8]), arcDigits(x[8:], false)
		}
	}
	return arcZero(x[8:]), arcBase25 + arcDigits(x[:8], true)
}

func arcUnpair(x *[16]byte, p, q uint64) {
	if q < arcBase25 {
		arcPutZero(x[:8], p)
		arcPutDigits(x[8:], q, false)
	} else {
		arcPutDigits(x[:8], q-arcBase25, true)
		arcPutZero(x[8:], p)
	}
}
