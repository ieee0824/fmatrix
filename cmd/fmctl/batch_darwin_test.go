package main

import "testing"

func TestBatchVersion(t *testing.T) {
	x := problem{make([]float32, 4*8), make([]float32, 8*8), 4, 8, 8, 32, 32}
	for i, name := range batchNames {
		if _, _, ok := x.chooseFor(name, 33); ok {
			t.Fatal("old version", name)
		}
		req, got, ok := x.chooseFor(name, 34)
		if !ok || got != name || word(req, 0) != uint32(120+i) || len(req) != 24+4*8*12 {
			t.Fatal("encoding", name)
		}
	}
}
