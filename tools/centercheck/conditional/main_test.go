package main

import "testing"

func TestSuffixOracles(t *testing.T) {
	if len(named()) != 7 {
		t.Fatal("missing named case")
	}
	regress(false)
	large()
}
