package digitwork

import (
	"math/big"
	"testing"
)

// Integer-only cross-check of the raw carry events for b=195.
// If S_w is a sum of w independent uniform trits and R_w counts
// strings with |S_w|>97, the conditional probability is R_w / 3^w.
// Horner evaluation with factors 3 and 9, respectively, removes all
// denominators until the last step. The two complete counts have
// denominators 9^K (one dot) and 27^K (two sharing a line).
func TestPostRetryExact(t *testing.T) {
	const k = postRetryK
	var counts, next [k + 2]big.Int
	counts[0].SetInt64(1)
	var p, q, weight, h, tail, val big.Int
	weight.SetInt64(1)
	three, nine := big.NewInt(3), big.NewInt(9)
	for w := 0; w <= k; w++ {
		if w > 0 {
			next[0].Lsh(&counts[1], 1)
			next[0].Add(&next[0], &counts[0])
			for i := 1; i <= w; i++ {
				next[i].Add(&counts[i], &counts[i+1])
				next[i].Add(&next[i], &counts[i-1])
			}
			for i := 0; i <= w; i++ {
				counts[i], next[i] = next[i], counts[i]
			}
			weight.Mul(&weight, h.SetInt64(int64(2*(k-w+1))))
			weight.Quo(&weight, h.SetInt64(int64(w)))
		}
		tail.SetInt64(0)
		for i := 98; i <= w; i++ {
			tail.Add(&tail, &counts[i])
		}
		tail.Lsh(&tail, 1)
		val.Mul(&tail, &weight)
		p.Mul(&p, three)
		p.Add(&p, &val)
		q.Mul(&q, nine)
		q.Add(&q, val.Mul(&val, &tail))
	}
	pow := func(x int64) *big.Int { return new(big.Int).Exp(big.NewInt(x), big.NewInt(k), nil) }
	one, two := new(big.Rat).SetFrac(&p, pow(9)), new(big.Rat).SetFrac(&q, pow(27))
	a := big.NewRat
	if one.Cmp(a(480250, 100000000000)) < 0 || one.Cmp(a(480251, 100000000000)) > 0 || two.Cmp(a(24428, 1000000000000000)) > 0 {
		t.Fatal("marginal or joint bound", one.FloatString(20), two.FloatString(20))
	}
	const n, d = 2 * postRetryG * postRetryN, 2*postRetryG + postRetryN - 2
	x := a(4865, 1000000000)
	// H <= 1/(1-dx). Verify pH<=x and a lower bound on the
	// exponent in the upper bound for avoiding all raw carries.
	upper := new(big.Rat).Sub(a(1, 1), new(big.Rat).Mul(a(d, 1), x))
	upper.Inv(upper)
	if new(big.Rat).Mul(one, upper).Cmp(x) > 0 {
		t.Fatal("inductive inequality")
	}
	penalty := new(big.Rat).Mul(two, upper)
	penalty.Mul(penalty, a(d, 2))
	exponent := new(big.Rat).Mul(a(n, 1), new(big.Rat).Sub(one, penalty))
	if exponent.Cmp(a(15, 2)) <= 0 {
		t.Fatal("exponent")
	}
	sum, term := a(1, 1), a(1, 1)
	for i := int64(1); i <= 12; i++ {
		term.Mul(term, a(15, 2*i))
		sum.Add(sum, term)
	}
	if sum.Cmp(a(5000, 3)) <= 0 {
		t.Fatal("Taylor lower bound")
	}
	t.Log("marginal", one.FloatString(20), "joint", two.FloatString(20), "exponent at least", exponent.FloatString(8))
}
