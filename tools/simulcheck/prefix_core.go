package main

// A checked digit in [-a,a) and a proposed next digit in [-b,b) cannot
// differ by a nonzero multiple of q after a step of magnitude at most
// q-a-b. Initially the previous digit is zero, for which a=1 is sharp.
const (
	prefixMax    = 32768
	prefixCap    = 2304
	prefixOffset = 1 << 30
	prefixBad    = -1 << 31
)

type prefixRule struct {
	half            int32
	mixed, shortcut bool
}

// Choose the smallest multiple of eight at least 3.5*sqrt(t). The
// schedule depends on the left input alone. A constant width uses t=K.
func prefixChoice(t int, mixed, shortcut bool) prefixRule {
	if t < 1 || t > prefixMax || (shortcut && !mixed) {
		panic("prefix rule")
	}
	lo, hi := 0, 80
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if 256*mid*mid >= 49*t {
			hi = mid
		} else {
			lo = mid
		}
	}
	return prefixRule{int32(8 * hi), mixed, shortcut}
}

func (v prefixRule) radius() int {
	b := int(v.half)
	if v.shortcut {
		return b + (63*b-32)/twistBase
	}
	return b
}

func (v prefixRule) limit(old prefixRule) int {
	if v.shortcut {
		// The third candidate lies in the closed interval [-r,r].
		return twistBase - 1 - v.radius() - old.radius()
	}
	return twistBase - v.radius() - max(1, old.radius())
}

func prefixEncode(x [5]int32, mixed bool) twistCode {
	z := twistEncode(x, false)
	if mixed {
		z[1] = x[1] + 2048*(x[2]+31*x[3]-33*x[4])
	}
	return z
}

func prefixThird(u, v int32, mixed bool) int32 {
	if mixed {
		return u - ((u - v) << 5)
	}
	return u + 992*v
}

func (v prefixRule) accepts(z twistCode) bool {
	b := v.half
	p, r := z[0]+b, z[1]+b
	if p&2047 >= 2*b || r&2047 >= 2*b {
		return false
	}
	if v.shortcut {
		// Evaluate modulo q^2. Only bits 11..21 survive, even if int32
		// arithmetic wraps. The bias on this expression is q*b.
		return ((prefixThird(z[0], z[1], true)>>11)+b)&2047 < 2*b
	}
	return (prefixThird(p>>11, r>>11, v.mixed)+b)&2047 < 2*b
}

// Each of at most 64 finite contributions lies strictly between -2^24
// and 2^24. Biasing the first sum by 2^30 leaves its sign bit available
// to remember a rejection. Both the bias and flag vanish modulo q^2.
type prefixState [2]int32

func (s prefixState) update(delta twistCode, finite bool, v prefixRule) prefixState {
	if finite {
		s[0] += delta[0]
		s[1] += delta[1]
	}
	if !finite || !v.accepts(twistCode(s)) {
		s[0] |= prefixBad
	}
	return s
}

func (s prefixState) decode(mixed bool) (x [5]int32, ok bool) {
	if s[0] < 0 {
		return x, false
	}
	z := twistCode{s[0] - prefixOffset, s[1]}
	if !mixed {
		return z.decode(false), true
	}
	u, v := (z[0]+1024)>>11, (z[1]+1024)>>11
	d := u - v
	t := u - (d << 5)
	h := (t + 1024) >> 11
	return [5]int32{z[0] - (u << 11), z[1] - (v << 11), t - (h << 11), d + 65*h, -h}, true
}
