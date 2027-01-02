package main

import (
	"math/rand/v2"
	"testing"
)

func TestTurnWindows(t *testing.T) {
	rng := rand.New(rand.NewPCG(612003, 896))
	moves, steps := 0, 0
	for z := range 144 {
		n := 5 * (1 + rng.IntN(11))
		w := 2 * n / 5
		m, k := 11+rng.IntN(223), 1+rng.IntN(197)
		r := drawTritSource(rectCase{"turn-test", m, k, n, 612109 + uint64(z)}, 3072)
		p := r.wavesPlan()
		var fixed, flex, sweep int
		for _, v := range turnOrders(m, k, n) {
			buf := make([]float32, m*n)
			width, rows := 0, 0
			for _, c := range v.calls {
				if !c.add {
					rows += c.rows
				}
				safe := m*n - rows*w
				if !c.add {
					safe += c.rows * w
				}
				b := c.right(buf[:safe:safe], p.right[0], w, &p.values)
				if len(b) != w*c.d {
					t.Fatal("shape")
				}
				width = (c.hi - c.lo) * w
				a := buf[width : m*n-rows*w][:c.d*c.rows]
				c.left(a, p.left, k)
				for i, x := range a {
					if x != float32(r.a[(c.begin+i/c.d)*k+c.at+i%c.d]) {
						t.Fatal("left", z, c, i)
					}
				}
				for row := c.lo; row < c.hi; row++ {
					for i, x := range p.right[0][row*(w/2):][:w/2] {
						e := p.values[x]
						j := (row-c.lo)*w + i
						if buf[j] != e[0] || buf[j+w/2] != e[1] {
							t.Fatal("right", m, k, n, v.name, c, i, row)
						}
					}
				}
				// Overwrite everything except the currently live B.
				for i := range buf[width:] {
					buf[width+i] = 999999
				}
				steps++
			}
			moves += v.moves
			if rows != m {
				t.Fatal("rows", rows)
			}
			switch v.name {
			case "sweep":
				sweep = v.reads
			case "fixed":
				fixed = v.reads
			case "flex":
				flex = v.reads
			case "turn":
				if v.reads != k || v.moves != 0 {
					t.Fatal("once", m, k, n, v)
				}
			case "reload":
				if v.reads != k*v.bands || v.moves != 0 {
					t.Fatal("control")
				}
			}
		}
		if sweep < fixed || fixed < flex {
			t.Fatal(sweep, fixed, flex)
		}
	}
	if moves == 0 {
		t.Fatal("no moves exercised")
	}
	t.Log("steps", steps, "rows moved", moves)
}
