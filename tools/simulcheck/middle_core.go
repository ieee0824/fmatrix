package main

// Each position stores the two primary bases, the strict radii of
// the allowed carries, and the coefficient of the middle digit.
type middleStep struct{ b, c, p, q, beta int }
type middleRule [9]middleStep

// Nine triples under the uniform 380 support bound. Radix six
// followed by two nonconsecutive sets. The bitmap is test-only.
func middleNine() middleRule {
	b := [...]int{255, 255, 255, 255, 255, 255, 255, 255, 153}
	c := [...]int{154, 154, 154, 154, 153, 153, 165, 171, 276}
	w := [...]int{1, 6, 36, 216, 2592, 3888, 5184, 10368, 20736}
	var steps middleRule
	for i := range steps {
		p, q := 2, 3
		if i == 8 {
			p, q = 3, 2
		}
		steps[i] = middleStep{b[i], c[i], p, q, w[i]}
	}
	return steps
}

func middleChoice(k, count int) (v middleRule) {
	if k < 1 || k > 1152 || count < 1 || count > middleLength(k) {
		panic("middle shape")
	}
	switch {
	case k <= 512:
		for i, w := range [...]int{1, 4, 16, 64, 512, 2048, 8192, 32768} {
			if i < 4 {
				v[i] = middleStep{128, 256, 4, 2, w}
			} else {
				v[i] = middleStep{256, 128, 2, 4, w}
			}
		}
	case k <= 768:
		for i, w := range [...]int{1, 4, 256, 1024, 4096} {
			v[i] = middleStep{164, 176, 4, 4, w}
		}
		if count == 6 {
			v[2] = middleStep{130, 225, 5, 3, 256}
			v[3] = middleStep{219, 135, 3, 5, 1280}
			v[4] = middleStep{130, 225, 5, 3, 3840}
			v[5] = middleStep{219, 135, 3, 5, 19200}
		}
	case k <= 1024:
		for i, w := range [...]int{1, 6, 1332, 7992} {
			v[i] = middleStep{147, 144, 6, 6, w}
		}
	default:
		for i, w := range [...]int{1, 7, 2401, 16807} {
			v[i] = middleStep{132, 147, 7, 7, w}
		}
	}
	return
}

func middleLength(k int) int {
	switch {
	case k <= 512:
		return 8
	case k <= 768:
		return 6
	default:
		return 4
	}
}

// For powers of two both reciprocal products are exact until rounding
// to the nearest integer. The middle residual has integer magnitude
// <= c/2+0.5+4.01/b, hence <= ceil(c/2) for all choices here.
func (d middleStep) bounds() (r, s int) {
	r, s = d.b/2, (d.c+1)/2
	if d.b&(d.b-1) != 0 {
		r += 2
	}
	return
}

func (d middleStep) limits() (x, y int) {
	r, s := d.bounds()
	return d.b*d.p - 1 - r, d.c*d.q - d.p - s
}

// A check difference of zero is injective at zero. This does not
// imply that a nonzero difference identifies a particular carry.
// Try one carry, then certify the resulting digits before committing.
func (d middleStep) guess(delta int) (a, v int, ok bool) {
	switch delta {
	case d.beta:
		return -1, 0, true
	case -d.beta:
		return 1, 0, true
	case d.beta * d.c:
		return 0, 1, true
	case -d.beta * d.c:
		return 0, -1, true
	}
	return 0, 0, false
}
