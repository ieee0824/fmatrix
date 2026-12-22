package main

import "fmatrix/lowbit"

var conventionalTiles func(*lowbit.TileLeft) (*lowbit.TileLeft, error)

func (p *trial) tiles() {
	if !uses(p.names, "tile") {
		return
	}
	if p.w != 4 || p.x != 8 {
		panic("tile controls require signed 4-by-8-bit fixtures")
	}
	right := make([]*lowbit.TileRight, p.count)
	for q := range right {
		x, err := lowbit.PackTileRight(p.rhs(q), p.k, p.n)
		if err != nil {
			panic(err)
		}
		right[q] = x
	}
	for _, name := range []string{"tile", "tilebytes", "tilescaled"} {
		if !p.wantMethod(name) && !p.wantMethod(name+"-fresh") {
			continue
		}
		width := 4
		if name == "tilebytes" {
			width = 8
		}
		l, err := lowbit.PackTileLeft(p.a, p.m, p.k, width)
		if err != nil {
			panic(err)
		}
		if name == "tilescaled" {
			if conventionalTiles == nil {
				panic("tilescaled requires benchcontrol")
			}
			l, err = conventionalTiles(l)
			if err != nil {
				panic(err)
			}
		}
		p.integer(name, size{l.Bytes(), right[0].Bytes(), 0}, func(q int) error { return l.Mul(p.c, right[q]) })
		if p.wantMethod(name + "-fresh") {
			work, err := lowbit.NewTileWorkspace(p.k, p.n)
			if err != nil {
				panic(err)
			}
			p.integer(name+"-fresh", size{l.Bytes(), int64(p.k * p.n), work.Bytes()}, func(q int) error {
				return l.MulFresh(p.c, p.rhs(q), work)
			})
		}
	}
}
