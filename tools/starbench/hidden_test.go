package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"slices"
	"testing"
)

func TestHiddenSmall(t *testing.T) {
	defer single.Start()()
	if len(hiddenCases()) != 18 {
		t.Fatal("unexpected roster")
	}
	for _, s := range []spec{{"independent", 6, 1}, {"independent", 8, 1}, {"wide", 18, 2}} {
		f := s.hidden()
		for _, n := range []int{0, 1, 4} {
			for _, x := range f.methods(n) {
				x.Run()
				if n != 0 && x.Name != "blas" && testing.AllocsPerRun(2, x.Run) != 0 {
					t.Fatal(s, n, x.Name)
				}
			}
		}
	}
}

func TestUnitControl(t *testing.T) {
	f := spec{"independent", 6, 1}.hidden()
	f.limit = 1
	for _, n := range []int{1, 4} {
		q := f.query(n)
		m := q.method("unit", unitControl(f.fixture))
		m.Run()
		d, u := dense(f.fixture), unitControl(f.fixture)
		y, w := make([]int64, len(q.out)), make([]int64, u.work(n))
		for _, sign := range []int64{-1, 1} {
			x := q.x[:len(y)]
			for i := range x {
				x[i] = sign
			}
			d.mul(q.out, x, nil, n)
			u.mul(y, x, w, n)
			if !slices.Equal(y, q.out) {
				t.Fatal(sign, n)
			}
		}
	}
}

func TestHiddenReorder(t *testing.T) {
	if testing.Short() {
		t.Skip("nested example")
	}
	a, b := spec{"deep", 36, 6}.hidden(), spec{"again", 36, 6}.hidden()
	rows, _ := b.hiddenOrder()
	if a.height != b.height || a.limit != b.limit || a.limit != 56 {
		t.Fatal(a.height, b.height, a.limit)
	}
	for _, n := range []int{1, 4} {
		u, v := a.query(n), b.query(n)
		for i, r := range rows {
			for c := range benchpair.Changes {
				if !slices.Equal(u.want[(c*a.m+r)*n:][:n], v.want[(c*b.m+i)*n:][:n]) {
					t.Fatal(i, c, n)
				}
			}
		}
	}
}
