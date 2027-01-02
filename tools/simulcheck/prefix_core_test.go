package main

import (
	"math/rand/v2"
	"testing"
)

func TestPrefixInductionEndpoints(t *testing.T) {
	for _, a := range []int32{0, 8, 24, 128, 256, 512, 640} {
		for b := max(8, a); b <= 640; b += 8 {
			v := prefixRule{half: b}
			bound := int32(v.limit(prefixRule{half: a}))
			for _, prev := range []int32{-a, max(0, a-1)} {
				for inc := -bound; inc <= bound; inc++ {
					x := prev + inc
					if v.accepts(twistCode{x, 0}) != (-b <= x && x < b) {
						t.Fatal("endpoint", a, b, prev, inc)
					}
				}
			}
			// The same observed columns can occur for two different
			// answers one unit beyond the allowed increment.
			got := max(0, a-1) + bound + 1
			z := prefixEncode([5]int32{got}, false)
			if !v.accepts(z) || z.decode(false)[0] != -b || got == -b {
				t.Fatal("missing alias", a, b, got, z)
			}
		}
	}
}

func TestPrefixHistories(t *testing.T) {
	rng := rand.New(rand.NewPCG(313, 112))
	for _, kind := range []int{0, 1, 2} {
		mixed, shortcut := kind != 0, kind == 2
		var good, bad int
		for range 4000 {
			var x [5]int32
			s := prefixState{prefixOffset, 0}
			old := prefixRule{}
			for i := range 40 {
				v := prefixChoice(800*(i+1), mixed, shortcut)
				n := int32(v.limit(old))
				var step [5]int32
				for j := range step {
					d := int32(rng.IntN(2*int(n)+1)) - n
					if j < 3 && rng.IntN(50) != 0 {
						d = int32(rng.IntN(2*int(v.half))) - v.half - x[j]
						d = min(n, max(-n, d))
					}
					step[j] = d
				}
				z := prefixEncode(step, mixed)
				if z[0] >= 1<<24 || z[0] <= -(1<<24) || z[1] >= 1<<24 || z[1] <= -(1<<24) {
					step[3], step[4] = 0, 0
					z = prefixEncode(step, mixed)
				}
				for j := range x {
					x[j] += step[j]
				}
				s = s.update(z, true, v)
				y, ok := s.decode(mixed)
				if ok {
					if x != y {
						t.Fatalf("mode %d step %d %v => %v state=%v", kind, i, x, y, s)
					}
					good++
				} else {
					bad++
					if s.update(twistCode{-z[0], -z[1]}, true, v)[0] >= 0 {
						t.Fatal("lost refusal")
					}
					break
				}
				old = v
			}
		}
		if good < 10000 || bad < 100 {
			t.Fatal(kind, good, bad)
		}
	}
}

func TestPrefixOverflowFlag(t *testing.T) {
	for _, sign := range []int32{-1, 1} {
		for j := -1; j < 64; j++ {
			s := prefixState{prefixOffset, 0}
			for i := range 64 {
				// q^2 divides this increment, hence all low digits are 0.
				m := sign * (3 << 22)
				s = s.update(twistCode{m, -m}, i != j, prefixRule{half: 8})
				if (s[0] < 0) != (j >= 0 && j <= i) {
					t.Fatal(i, j, s)
				}
			}
		}
	}
}

func TestPrefixPartitions(t *testing.T) {
	rng := rand.New(rand.NewPCG(721, 114))
	for _, k := range []int{1, 17, 1000, 2048, 2304, 2305, 8192, 16384, 32768} {
		const m = 5
		a := make([]int8, m*k)
		for shape := range 3 {
			for i := range a {
				switch shape {
				case 0:
					a[i] = 0
				case 1:
					a[i] = 1
				default:
					a[i] = int8(rng.IntN(3) - 1)
				}
			}
			for _, fixed := range []bool{false, true} {
				for _, shortcut := range []bool{false, true} {
					steps := prefixSteps(a, m, k, fixed, shortcut, shortcut)
					at := 0
					old := prefixRule{}
					for _, p := range steps {
						if p.begin != at || p.end <= at || p.end-at > prefixCap || p.peak > p.rule.limit(old) {
							t.Fatal(p, k)
						}
						if p.end < k && p.end-at < prefixCap {
							next := p.rule
							if !fixed {
								next = prefixChoice(p.end+1, shortcut, shortcut)
							}
							exceed := false
							for i := range m {
								w := 0
								for _, x := range a[i*k+at : i*k+p.end+1] {
									if x != 0 {
										w++
									}
								}
								if w > next.limit(old) {
									exceed = true
								}
							}
							if !exceed {
								t.Fatal("nonmaximal interval", p)
							}
						}
						at, old = p.end, p.rule
					}
					if at != k || len(steps) > 64 {
						t.Fatal(k, len(steps))
					}
				}
			}
		}
	}
}
