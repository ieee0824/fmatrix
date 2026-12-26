package main

import (
	"maps"
	"testing"
)

func TestSmallCensus(t *testing.T) {
	for i, expected := range []int{1, 2, 5, 13, 33, 89, 240} {
		n := 3 + i
		count := 0
		necklaces(n, func(word string) {
			g := decode(word)
			if g.n != n || g.length < 3 {
				t.Fatal(word)
			}
			count++
		})
		if count != expected {
			t.Fatal(n, count, expected)
		}
	}
	a, b := census(3, false), census(3, true)
	if !maps.Equal(a.winners, b.winners) || b.bfs != 20160 || a.starts != b.starts {
		t.Fatal(a, b)
	}
}

func TestColoring(t *testing.T) {
	// Changing the starting vertex and reversing the direction cannot
	// change the colored graph. The root of the three-node tree stays red.
	a := colored("(()())(())()", 1|1<<3)
	b := colored("()(())(()())", 1<<1|1<<3)
	if a != b {
		t.Fatal(a, b)
	}
}
