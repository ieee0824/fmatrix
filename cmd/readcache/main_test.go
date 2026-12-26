package main

import (
	"bytes"
	"testing"
)

func TestWriteDoesNotAllocate(t *testing.T) {
	trace := []uint32{store | workStart, store | workStart, workStart, workStart | store, workStart}
	for mode := range modes {
		want := counts{1, 2, 1}
		if mode == 0 {
			want = counts{0, 1, 0}
		}
		if got := replay(trace, policy(mode), 0, 0); got != want {
			t.Fatal(mode, got)
		}
	}
}

func TestGlobalCounter(t *testing.T) {
	// Two sets, four compulsory fills each. The replacement in
	// the first set chooses way 0, so the second set must evict way 1.
	trace := []uint32{0, 128, 256, 384, 1, 129, 257, 385, 512, 513, 1}
	if got := replay(trace, roundVictim, 0, 0); got.read != 10 {
		t.Fatal(got)
	}
	if got := replay(trace, roundVictim, 3, 0); got.read != 11 {
		t.Fatal(got)
	}
	if got := replay(trace, readLRU, 0, 0); got.read != 11 {
		t.Fatal(got)
	}
}

func TestCounterAdvance(t *testing.T) {
	trace := []uint32{0, 128, 256, 384, 1, 512, 0}
	if replay(trace, roundVictim, 0, 0).read != 7 || replay(trace, roundFill, 0, 0).read != 6 {
		t.Fatal("RR advance")
	}
}

func TestPolicyShift(t *testing.T) {
	trace := []uint32{0, 128, 256, 384, workStart, 0}
	if replay(trace, readLRU, 0, 0).read != 6 || replay(trace, readLRU, 0, 1).read != 5 {
		t.Fatal("shift")
	}
	for _, s := range [][]byte{nil, {1}, {0, 0, 0, 0}, {255, 255, 255, 255}} {
		if run(bytes.NewReader(s), new(bytes.Buffer)) == nil {
			t.Fatal("truncated", s)
		}
	}
}
