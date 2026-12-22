package main

import (
	"fmatrix/lowbit"
	"strconv"
	"strings"
)

type indexSize struct {
	bits, exceptions, slots int
	order                   string
}

var rankIndex func(*lowbit.IndexedLeft, []int32, *lowbit.Right, []int8, bool) error
var referenceIndex func(*lowbit.IndexedLeft) *lowbit.IndexedLeft
var goIndex func(*lowbit.IndexedLeft, []int32, *lowbit.Right, []int8) error

func (p *trial) indexes(l *lowbit.Left, r []*lowbit.Right) {
	if !uses(p.names, "idx") {
		return
	}
	if p.w != 4 || p.x != 8 || p.m%8 != 0 || p.k%16 != 0 {
		panic("index trials need full four-bit by byte tiles")
	}
	p.index = make(map[string]indexSize)
	for _, name := range p.names {
		bits := 0
		switch name {
		case "idxshared", "idxsharedgo", "idxlocal", "idxlocalgo", "idx", "idxearly", "idxword", "idxgo", "idxall", "idxstrip", "idxrows":
		case "idxshared4", "idxshared5", "idxshared6", "idxshared7":
			bits, _ = strconv.Atoi(name[len("idxshared"):])
		case "idxlocal4", "idxlocal5", "idxlocal6", "idxlocal7":
			bits, _ = strconv.Atoi(name[len("idxlocal"):])
		case "idx1", "idx2", "idx3", "idx4", "idx5", "idx6", "idx7":
			bits, _ = strconv.Atoi(name[3:])
		default:
			continue
		}
		isRank := name == "idxearly" || name == "idxword"
		useGo := name == "idxgo" || name == "idxlocalgo" || name == "idxsharedgo"
		if isRank && rankIndex == nil || useGo && goIndex == nil {
			continue
		}
		var e *lowbit.IndexedLeft
		var err error
		if strings.HasPrefix(name, "idxshared") {
			e, err = l.SharedIndex(bits)
		} else if strings.HasPrefix(name, "idxlocal") {
			e, err = l.BlockIndex(bits)
		} else if name == "idxrows" {
			e, err = l.IndexRows()
		} else {
			e, err = l.Index(bits)
		}
		if err != nil {
			panic(err)
		}
		if !isRank && !useGo && referenceIndex != nil {
			e = referenceIndex(e)
		}
		bits, n := e.Encoding()
		var order [8]byte
		for j, v := range e.RowOrder() {
			order[j] = '0' + v
		}
		p.index[name] = indexSize{bits, n, e.LocalTable(), string(order[:])}
		one := e.WorkBytes()
		use := 0
		if one != 0 {
			full := p.m * p.k / 2
			use = min(full, max(1, (32<<10)/one)*one)
			if name == "idxall" {
				use = full
			}
			if name == "idxstrip" {
				use = one
			}
		}
		work := make([]int8, use)
		s := size{e.Bytes(), r[0].Bytes(), int64(use)}
		if isRank {
			p.integer(name, s, func(i int) error { return rankIndex(e, p.c, r[i], work, name == "idxword") })
		} else if useGo {
			p.integer(name, s, func(i int) error { return goIndex(e, p.c, r[i], work) })
		} else {
			p.integer(name, s, func(i int) error { return e.Mul(p.c, r[i], work) })
		}
	}
}
