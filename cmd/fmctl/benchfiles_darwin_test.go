package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileBenchmark(t *testing.T) {
	k, s, a, b, r, o := *kind, *shapes, *leftFile, *rightFile, *benchReps, *methods
	defer func() { *kind, *shapes, *leftFile, *rightFile, *benchReps, *methods = k, s, a, b, r, o }()
	dir := t.TempDir()
	*kind, *shapes, *leftFile, *rightFile, *benchReps, *methods = "files", "2x3x1", filepath.Join(dir, "a"), filepath.Join(dir, "b"), 3, "ijk"
	for name, count := range map[string]int{*leftFile: 6, *rightFile: 3} {
		if err := os.WriteFile(name, make([]byte, 4*count), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := bench(nil); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"2x3x2", "2x3x1,2x3x1", "1x3x1"} {
		*shapes = s
		if err := bench(nil); err == nil {
			t.Fatal("accepted", s)
		}
	}
	*shapes = "2x3x1"
	for _, r := range []int{-1, 10001} {
		*benchReps = r
		if err := bench(nil); err == nil {
			t.Fatal("accepted repetitions", r)
		}
	}
}
