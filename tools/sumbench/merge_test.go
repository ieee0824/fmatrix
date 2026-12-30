package main

import (
	"testing"
)

func TestMergeCounts(t *testing.T) {
	for i, d := range mergeExamples() {
		for j, name := range []string{"chain", "trie", "tree", "half"} {
			want := [4][4]int{{196, 139, 117, 122}, {2453, 924, 558, 605}, {35384, 6099, 2267, 2721}, {11548, 3403, 1902, 2128}}
			p := mergePlan(d, name)
			if p.adds+p.muls != want[i][j] {
				t.Fatal(d.name, name, p.adds, p.muls, want[i][j])
			}
			queries(d, 4).method(name, p).Run()
		}
	}
}
