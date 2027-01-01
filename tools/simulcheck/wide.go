package main

// Each digit must fit the given signed interval for any partial sum.
// The high digit has more space when the radix is smaller.
type digitLimits struct{ base, low, high int }

var widePair = digitLimits{5794, 2895, 2895}
var wideTriples = [...]digitLimits{{322, 160, 161}, {310, 154, 174}}

func (d digitLimits) maximum(digits int) int {
	v := d.high
	for i := 1; i < digits; i++ {
		v = v*d.base + d.low
	}
	return v
}
