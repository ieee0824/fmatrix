package main

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestSevenBox(t *testing.T) {
	var price int32
	for r, h := range sevenH {
		sum := int32(23)
		for _, v := range h {
			sum += sevenMag(v)
		}
		price = max(price, sum)
		for i := range 4 {
			var want int32
			if i < 3 {
				want += h[i]
			}
			if i > 0 {
				want -= h[i-1]
			}
			if 11*sevenD[r][i]-12*sevenD[r+1][i] != want {
				t.Fatal("UD and HB", r, i)
			}
		}
	}
	if price != sevenPrice || 839*price > 1<<24 {
		t.Fatal(price)
	}
	for i, b := range sevenD {
		var sum, norm int32
		for _, v := range b {
			sum += v
			norm += sevenMag(v)
		}
		if sum != sevenStep[i] || 2*b[i]-norm < 1331 {
			t.Fatal("diagonal", i, sum, norm)
		}
	}
	lows := [5]int32{0, 20000, 20000, 20000, 20000}
	for n := range 81 {
		var z sevenHint
		k, i := 0, n
		for j := range z {
			z[j] = int32(i%3 - 1)
			i /= 3
			if z[j] != 0 {
				k++
			}
		}
		var m int32
		for _, b := range sevenD {
			var sum int32
			for j, y := range b {
				sum += y * z[j]
			}
			m = max(m, sevenMag(sum))
		}
		lows[k] = min(lows[k], m)
	}
	if lows != [5]int32{0, 1677, 1692, 1708, 1728} {
		t.Fatal(lows)
	}
}

func TestSevenEndpoints(t *testing.T) {
	var cases, reads, maxTries int
	for _, k := range []int32{838, 839} {
		for n := range 78125 {
			var x sevenValues
			v := n
			for j := range x {
				x[j] = [5]int32{-k, 1 - k, 0, k - 1, k}[v%5]
				v /= 5
			}
			got, count, seen := sevenSolve(sevenMix(x), k, func() sevenHint {
				if k != 839 {
					t.Fatal("unexpected input read")
				}
				reads++
				return sevenFirst(x)
			})
			if got != x || count > 8 || count < 1 || seen && k != 839 {
				t.Fatal(k, x, got, count, seen)
			}
			maxTries = max(maxTries, count)
			cases++
		}
	}
	if reads == 0 || maxTries != 8 {
		t.Fatal(reads, maxTries)
	}
	t.Log("box cases", cases, "reads", reads, "max trials", maxTries)
	a := sevenValues{839}
	b := sevenValues{-838, 126, 116, 106, 1, 0, 0}
	if sevenMix(a) != sevenMix(b) || sevenMix(a) != (sevenWords{9229, 0, 0}) {
		t.Fatal("missing collision")
	}
	for i := range 4 {
		for _, sign := range []int32{-1, 1} {
			for _, start := range []int32{838, 839} {
				var x, y sevenValues
				x[i] = sign * start
				for j := range 4 {
					y[j] = x[j] - sign*sevenD[j][i]
				}
				if i > 0 {
					y[4+i-1] -= sign
				}
				if i < 3 {
					y[4+i] += sign
				}
				if sevenMix(x) != sevenMix(y) {
					t.Fatal("collision", x, y)
				}
				for _, ans := range []sevenValues{x, y} {
					v, _, seen := sevenSolve(sevenMix(ans), 839, func() sevenHint { return sevenFirst(ans) })
					if !seen || v != ans {
						t.Fatal("read", ans, v)
					}
				}
			}
		}
	}
}

func TestSevenRight(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 839))
	cases, reads, worst := 0, 0, 0
	for _, k := range []int32{331, 511, 640, 768, 838, 839} {
		for trial := range 256 {
			var want sevenValues
			var z [3]float32
			var hint sevenHint
			pos := rng.Int32N(k)
			for l := range k {
				var b sevenValues
				a := rng.Int32N(3) - 1
				if trial < 128 {
					a = 1
				}
				for i := range b {
					b[i] = rng.Int32N(3) - 1
					if trial < 128 {
						b[i] = int32(2*((trial>>i)&1) - 1)
					}
					want[i] += a * b[i]
					if l == pos && i < 4 {
						hint[i] = a * b[i]
					}
				}
				for i, v := range sevenMix(b) {
					z[i] += float32(a) * float32(v)
				}
			}
			var obs sevenWords
			for i, v := range z {
				obs[i] = int32(v)
			}
			if obs != sevenMix(want) {
				t.Fatal("FP32", z, want)
			}
			x, n, _ := sevenSolve(obs, k, func() sevenHint { reads++; return hint })
			if x != want {
				t.Fatal(k, trial, x, want)
			}
			worst = max(worst, n)
			cases++
		}
	}
	t.Log("single dots", cases, "hints", reads, "max trials", worst)
}

// Certify the estimates in the fixed-U proof with integer and
// rational arithmetic, including the strict endpoints.
func TestSevenFixed(t *testing.T) {
	for _, c := range [][5]int{{1677, 19985, 19669, -1050, -998}, {1679, 19996, 19800, -1032, -1001}} {
		q, p, low := c[0], c[1], c[2]
		hi := p - 23
		width := (q-1)*p + 1
		// N^2 > [1+(low-1)*P*(q^2-1)] * width^4
		variance := lplus(num(1), ltimes(num(low-1), ltimes(num(p), num(q*q-1))))
		if power(num(q), 14).Cmp(ltimes(variance, power(num(width), 4))) <= 0 {
			t.Fatal("diagonal", c)
		}
		if power(num(q), 7).Cmp(ltimes(num(2*(q-1)*(p-low)+1), power(num(width), 2))) <= 0 {
			t.Fatal("distinct", c)
		}
		for i, h := range []int{low, hi} {
			trace := new(big.Rat)
			for j, v := range sevenStep {
				trace.Sub(trace, big.NewRat(int64(q), int64(v)))
				if j < 3 {
					trace.Add(trace, big.NewRat(int64(h), 11*int64(v)))
				}
			}
			result := trace.Cmp(big.NewRat(int64(c[3+i]), 1000))
			if i == 0 && result <= 0 || i == 1 && result >= 0 {
				t.Fatal("trace", c, trace)
			}
		}
		bound := big.NewRat(int64(hi-11*q), 11*1331)
		if r := big.NewRat(int64(12*q-low), 12*1331); r.Cmp(bound) > 0 {
			bound = r
		}
		bound.Add(bound, big.NewRat(3*int64(hi-low), 11*1452))
		if bound.Cmp(big.NewRat(16, 100)) >= 0 {
			t.Fatal("columns", c, bound)
		}
	}
	total := 0
	sevenEliminate(func(c, v int, tau [4]int, spare [3]int, best int) {
		if best <= 0 {
			t.Fatal("valid matrix", c, v, tau, spare)
		}
		total += 25
	})
	if total != 175 {
		t.Fatal(total)
	}
	t.Log("eliminated", total)
	p := plan{k: 840, n: 7, m: 3, q: num(1681)}
	if p.lower().Int64() != 20000 || ((1<<24)-1)/839 >= 20000 {
		t.Fatal("840 limit")
	}
}
