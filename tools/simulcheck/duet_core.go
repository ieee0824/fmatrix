package main

// Two adjacent moduli split a shared fifth answer between two products.
// Q and the product of moduli have room for nearest-integer rounding.
type duetRule struct{ q, g int }

func duetChoice(k int) duetRule {
	if k < 1 || k > 4096 {
		panic("two-product depth")
	}
	q := 2*max(k, 512) + 6
	g := 1
	for g*(g+1) < q {
		g++
	}
	return duetRule{q, g}
}

func (r duetRule) encode(t [5]int) (int, int) {
	return t[0] + r.q*(t[4]+r.g*t[1]), t[2] + r.q*(t[4]+(r.g+1)*t[3])
}

// The scalar tail derives both lower digits from exact remainders.
// The vector form uses the same three divisions rounded to integers.
func (r duetRule) decode(a, b int) (t [5]int) {
	q, g := r.q, r.g
	t[0], t[2] = centeredOdd(a, q), centeredOdd(b, q)
	p, s := (a-t[0])/q, (b-t[2])/q
	e := p - g*(s-p)
	period := g * (g + 1)
	t[4] = centeredOdd(e, period)
	d := (e - t[4]) / period
	t[3] = s - p + g*d
	t[1] = t[3] + d
	return
}

type duetTable struct {
	rule   duetRule
	values [256][2]float32
}

func duetLookup(k int) *duetTable {
	t := &duetTable{rule: duetChoice(k)}
	for i := 0; i < 243; i++ {
		var col [5]int
		for j, x := range tritTable[i] {
			col[j] = int(x)
		}
		a, b := t.rule.encode(col)
		t.values[i] = [2]float32{scaledUnit * float32(a), scaledUnit * float32(b)}
	}
	return t
}

func (t *duetTable) expandRight(dst []float32, src []byte, h int) {
	if h <= 0 || len(src)%h != 0 || len(dst) != 2*len(src) {
		panic("paired modulus shape")
	}
	for j := 0; j < len(src); j += h {
		lo, hi := dst[2*j:][:h], dst[2*j+h:][:h]
		for i, c := range src[j:][:h] {
			v := t.values[c]
			lo[i], hi[i] = v[0], v[1]
		}
	}
}
