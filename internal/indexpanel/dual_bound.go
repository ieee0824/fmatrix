//go:build !armprobe || dualprobe

package indexpanel

import "math/bits"

// Adjacent full stripes have constant prediction differences. Allow a
// different low table per single stripe or adjacent pair, charging the
// full low-table fee to exactly one group (and zero to all others).
// In an uncharged pair any base permits both signs of a unit difference.
// Thus the base price and choice can be settled in the charged group.
func dualLiteral(w, n int) int { return min(w, 1+n-w) }

func dualPair(q, n, top, tail, other, d, c int) (radixBill, radixBill) {
	// First n bits overlap. top is their count in the first stripe,
	// tail counts the rest of that stripe, other counts the second.
	o := tail + (top+other-d)/2
	z := q - o - d
	plus, minus := n-other+top, n+other-top
	free := cheaperBill(radixBill{c * d, d}, radixBill{1 + c*min(plus, minus), min(plus, minus)})
	paid := radixBill{c*d + min(o, 1+z), d}
	paid = cheaperBill(paid, radixBill{c*plus + min(1+tail, 2+q-top-tail), plus})
	paid = cheaperBill(paid, radixBill{c*minus + min(1+q-n-tail, 1+top+tail), minus})
	return free, paid
}

func dualMax(x, y radixBill) radixBill {
	if x.less(y) {
		return y
	}
	return x
}

// The rank directory stores the less common bit. Convert back before
// charging the asymmetry of the optional positive base.
func (u *raggedBuilder) dualOnes(j, t int) int {
	r := u.rank(j, t)
	if 2*u.ones[j] > u.m {
		return t - r
	}
	return r
}

func dualChunk(x []uint32, t int) uint32 {
	i, s := t>>5, uint(t&31)
	v := x[i] >> s
	if s != 0 && i+1 < len(x) {
		v |= x[i+1] << (32 - s)
	}
	return v
}

func (u *raggedBuilder) dualDistance(j, t, n, q int) int {
	x := u.rare[j*u.pitch : (j+1)*u.pitch]
	d := 0
	for n > 0 {
		b := dualChunk(x, t) ^ dualChunk(x, t+q)
		if n < 32 {
			b &= 1<<n - 1
		}
		d += bits.OnesCount32(b)
		n -= 32
		t += 32
	}
	return d
}

// The states are maxima of lower bounds, not candidate encodings.
// Charge the distinguished group before this stripe, or here, but
// never twice. With two stripes the charged pair is the exact answer.
func (u *raggedBuilder) dualBound(j int, s raggedShape) radixBill {
	q := s.b
	prior := u.dualOnes(j, q)
	if s.a == 2 {
		t := u.dualOnes(j, s.p)
		_, v := dualPair(q, s.p, t, prior-t, u.ones[j]-prior, u.lag(j, q), u.price)
		return v
	}
	var f0, f1, g0 radixBill
	g1 := radixBill{units: dualLiteral(prior, q)}
	end := prior
	for i := 1; i < s.a; i++ {
		n := s.length(false, i)
		next := u.dualOnes(j, i*q+n)
		w := next - end
		top := prior
		if n < q {
			top = u.dualOnes(j, (i-1)*q+n) - (end - prior)
		}
		d := u.dualDistance(j, (i-1)*q, n, q)
		free, paid := dualPair(q, n, top, prior-top, w, d, u.price)
		g := dualMax(g1, f1.extra(dualLiteral(w, n)))
		g = dualMax(g, f0.add(paid))
		if i > 1 {
			g = dualMax(g, g0.add(free))
		}
		g0, g1 = g1, g
		f0, f1 = f1, dualMax(f1, f0.add(free))
		end, prior = next, w
	}
	return g1
}

// Simultaneous lower bound for every width, computed from the variety
// of length-b words and minority counts in disjoint octets. A failed
// rejection need not imply that any particular width can win.
func (u *raggedBuilder) dualDiversity(j, b int, seen []uint32) (int, int) {
	clear(seen)
	x := u.rare[j*u.pitch : (j+1)*u.pitch]
	mask := uint32(1<<b) - 1
	var word uint32
	minority := 0
	for t := range u.m {
		word = (word<<1 | ((x[t>>5] >> uint(t&31)) & 1)) & mask
		if t+1 >= b {
			seen[word>>5] |= 1 << (word & 31)
		}
		if t&7 == 7 {
			n := bits.OnesCount8(uint8(word))
			minority += min(n, 8-n)
		}
	}
	if n := u.m & 7; n != 0 {
		w := bits.OnesCount32(word & (1<<n - 1))
		minority += min(w, n-w)
	}
	d := 0
	for _, v := range seen {
		d += bits.OnesCount32(v)
	}
	return d, minority
}

func dualWordPrices(m, b, d, minority, c int) (int, int) {
	// b >= 8, choose at most 19 bits even at m=65535.
	patterns := (1 << (1 + b/2)) + (1 << (1 + (b-1)/2)) - 2
	small := c * ((max(0, d-patterns) + b - 1) / b)
	diff := max(0, d-2*b+1)
	den := int64(m + diff - 1)
	large := min((c*diff+b-1)/b, int((int64(minority+4)*int64(diff)+den-1)/den)) - 4
	return small, max(large, 0)
}

func (u *raggedBuilder) dualReject(limit, unit int) bool {
	if u.m < 1024 {
		return false
	}
	b := bits.Len(uint(u.m-1)) + 2
	if u.m > 16384 {
		b++
	}
	seen := make([]uint32, 1<<(b-5))
	root := 1
	for (root+1)*(root+1) <= u.m {
		root++
	}
	price := 4 + unit*(root+(u.m+root-1)/root)
	// floor(sqrt(m)) sometimes misses the minimum by one.
	price = min(price, 4+unit*(root+1+(u.m+root)/(root+1)))
	small, large := price, price
	for _, j := range u.reps[:u.distinct] {
		if u.ones[j] == 0 {
			continue
		}
		if u.ones[j] == u.m {
			small += u.copies[j]
			large += u.copies[j]
			continue
		}
		d, r := u.dualDiversity(j, b, seen)
		lo, hi := dualWordPrices(u.m, b, d, r, u.price)
		small += u.copies[j] * max(1, lo)
		large += u.copies[j] * max(1, hi)
		if min(small, large) >= limit {
			return true
		}
	}
	return false
}
