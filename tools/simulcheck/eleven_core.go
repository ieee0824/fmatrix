package main

// Three ambiguous middle digits share one indivisible base-5 check.
// Its coefficient 128 also leaves room for a separate high answer.
const elevenLo = 820
const elevenMid = 200

func elevenEncode(x [11]int) (z [4]int) {
	for j := range 3 {
		z[j] = x[j] + elevenLo*(x[4+j]+elevenMid*x[7+j])
	}
	z[3] = x[3] + elevenLo*(x[7]+5*x[8]+25*x[9]+128*x[10])
	return
}

func elevenRead(z [4]int, n int) (x [11]int, ok bool) {
	var u [4]int
	for j, r := range z {
		x[j] = centeredOdd(r, elevenLo)
		if n+sidonAbs(x[j]) >= elevenLo {
			return x, false
		}
		u[j] = (r - x[j]) / elevenLo
	}
	for j := range 3 {
		x[4+j] = centeredOdd(u[j], elevenMid)
		x[7+j] = (u[j] - x[4+j]) / elevenMid
	}
	d := u[3] - x[7] - 5*x[8] - 25*x[9]
	if d%128 != 0 {
		return x, false
	}
	x[10] = d / 128
	return x, true
}
