package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCarryWidenLimits(t *testing.T) {
	for _, k := range []int{512, 1024} {
		r := &rowData{m: 18, k: k, n: 1, a: make([]int8, 18*k)}
		for i := range r.a {
			r.a[i] = 1
		}
		p := r.carryRows()
		left := slices.Clone(p.left)
		before := slices.Clone(p.packets)
		changed := p.widen(r)
		if k == 512 && (changed != 0 || !slices.Equal(left, p.left) || !slices.Equal(before, p.packets)) {
			t.Fatal("failed restoration", before, p.packets)
		}
		if k == 1024 && changed == 0 {
			t.Fatal("missed slack", before)
		}
		for g, q := range p.packets {
			if q.u != before[g].u && q.b*q.u+1 < 2*q.t-1 {
				t.Fatal(q)
			}
		}
		if p.widen(r) != 0 {
			t.Fatal("not idempotent")
		}
	}
}

func TestCarrySums(t *testing.T) {
	var ambiguous, total int
	for m := 2; m <= 9; m++ {
		for pow := m; pow <= 128; pow *= m {
			for _, b := range []int{3, 5, 9, 15, 65, 89, 127, 155, 179, 255} {
				pk := carryPacket{b: b, m: m, t: pow, u: (pow + b - 2) / b}
				p := b*pk.u + 1
				for a := 1 - pow; a < pow; a++ {
					for c := 1 - pow; c < pow; c++ {
						d := b*c - p*a
						x, y, two := pk.totals(d)
						total++
						if two {
							ambiguous++
							if b%m == 0 && p%m == 0 {
								t.Fatal("indistinguishable", pk)
							}
						}
						if (d == 0) != (a == 0 && c == 0) || !(x == a && y == c || two && x-b == a && y-p == c) {
							t.Fatal(pk, a, c, d, x, y, two)
						}
					}
				}
			}
		}
	}
	if ambiguous == 0 {
		t.Fatal("no ambiguous carry sums")
	}
	t.Log(total, ambiguous)
}

func TestCarryRepair(t *testing.T) {
	gen := rand.New(rand.NewPCG(579, 742))
	var total carryStats
	for _, s := range [][3]int{{2, 255, 12}, {3, 177, 7}, {4, 179, 6}, {5, 155, 5}, {6, 127, 4}, {8, 127, 5}, {9, 127, 3}, {25, 89, 2}} {
		m, b, h := s[0], s[1], s[2]
		pow := 1
		for range h {
			pow *= m
		}
		pk := carryPacket{count: h, b: b, m: m, t: pow, u: (pow + b - 2) / b}
		// Choose supports that put both carries within [-m+1,m-1].
		width := min(2047, b*m-b/2-5-(m-1))
		r := &rowData{m: 3 * h, n: 1, k: width, a: make([]int8, 3*h*width)}
		r.b[0] = make([]int8, width)
		for k := range width {
			r.b[0][k] = 1
		}
		p := &carryRows{h: h, weight: make([]int, 3*h)}
		dst, want := make([]float32, 3*h), make([]float32, 3*h)
		for trial := 0; trial < 317; trial++ {
			clear(r.a)
			d, power := 0, 1
			for i := range h {
				x, y := gen.IntN(2*width+1)-width, gen.IntN(2*width+1)-width
				if trial < 4 {
					x = width * (1 - 2*(trial&1))
					y = width * (1 - 2*(trial>>1))
				}
				for layer, v := range [2]int{x, y} {
					row := i + layer*h
					w := oddAbs(v)
					p.weight[row] = w
					for k := range w {
						r.a[row*width+k] = int8(oddSign(v))
					}
				}
				z := gen.IntN(31) - 15
				want[i], want[h+i], want[2*h+i] = float32(x), float32(y), float32(z)
				lo := centeredOdd(x, b)
				if oddAbs(lo) >= b/2-2 && trial&1 != 0 {
					lo -= oddSign(lo) * b
				}
				a := (x - lo) / b
				mid := centeredOdd(y+a, b)
				if oddAbs(mid) >= b/2-2 && trial&2 != 0 {
					mid -= oddSign(mid) * b
				}
				c := (y + a - mid) / b
				if oddAbs(a) >= m || oddAbs(c) >= m {
					t.Fatal(s, trial, x, y, a, c)
				}
				dst[i], dst[h+i], dst[2*h+i] = float32(lo), float32(mid), float32(z+c)
				d += power * ((y - mid) - pk.u*(x-lo))
				power *= m
			}
			if d != 0 {
				p.repair(r, pk, dst, 0, 0, d, &total)
			}
			for i, v := range dst {
				if v != want[i] {
					t.Fatal(s, trial, d, i, v, want[i])
				}
			}
		}
	}
	if total.ambiguous == 0 || total.changed == 0 || total.dots == 0 {
		t.Fatal(total)
	}
}

func TestCarryPacking(t *testing.T) {
	rng := rand.New(rand.NewPCG(579, 2))
	for _, k := range []int{1, 255, 288, 320, 384, 511, 512, 513, 640, 768, 1024, 1025, 1399, 2047} {
		for _, m := range []int{1, 2, 3, 13, 17, 18, 23, 36, 43, 171} {
			r := &rowData{m: m, n: 1, k: k, a: make([]int8, m*k)}
			for pattern := range 3 {
				for i := range r.a {
					if pattern == 0 {
						r.a[i] = 1
					} else if pattern == 1 {
						r.a[i] = int8(rng.IntN(3)) - 1
					} else {
						r.a[i] = 1 - 2*int8(i/k%2)
					}
				}
				p := r.carryRows()
				done := 0
				for group, pk := range p.packets {
					if pk.first != done || pk.count < 1 || pk.b*pk.u+1 < pk.t || pk.t > 32768 {
						t.Fatal(k, m, pk)
					}
					if k <= 512 && pk.count < min(p.h-done, 6) {
						t.Fatal("six groups guaranteed", k, m, pk)
					}
					for i := done; i < done+pk.count; i++ {
						u, v, z := p.weight[i], p.weight[i+p.h], p.weight[i+2*p.h]
						a := (u + pk.b/2 + 4) / pk.b
						c := (v + pk.b/2 + 4 + a) / pk.b
						if max(a, c) >= pk.m || u+pk.b*(v+pk.b*z) > 1<<24-512 {
							t.Fatal("bound", k, m, pk)
						}
					}
					norm := 0
					for _, x := range p.left[(p.h+group)*k:][:k] {
						norm += oddAbs(int(x))
					}
					if norm > 1<<24 || int64(pk.t-1)/int64(pk.m-1)*int64(pk.u+1)*int64(pk.b/2+4) > 1<<24 {
						t.Fatal("auxiliary", k, m, pk, norm)
					}
					done += pk.count
				}
				if done != p.h {
					t.Fatal(k, m, done, p.h)
				}
			}
		}
	}
}

// Deliberately cancel the remaining difference after the first LOW
// digit. Only stopping at a pair boundary prevents a false acceptance.
func TestCheckRowPairBoundary(t *testing.T) {
	r := &rowData{m: 6, k: 768, n: 1, a: make([]int8, 6*768)}
	r.b[0] = make([]int8, 768)
	for i := range r.b[0] {
		r.b[0][i] = 1
	}
	want := []int{-633, -163, 636, 1, 367, 617}
	for i, x := range want {
		for j := range oddAbs(x) {
			r.a[i*768+j] = int8(oddSign(x))
		}
	}
	p := r.checkRows()
	if p.fallback || p.base[0] != 211 || p.base[1] != 163 {
		t.Fatal(p.base)
	}
	dst := []float32{0, 0, 0, 0, 370, 617}
	var st checkStats
	p.peel(r, dst, 0, 0, 2, 0, -633, &st)
	for i, x := range want {
		if dst[i] != float32(x) {
			t.Fatal(dst, want)
		}
	}
	if st.changed != 2 {
		t.Fatal(st)
	}
}
