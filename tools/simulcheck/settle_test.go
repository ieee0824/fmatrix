package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestScatterLoad(t *testing.T) {
	for _, spec := range []struct {
		outcomes string
		want     int
	}{{"yy", 2}, {"yyn", 2}, {"ynnyy", 5}, {"yn", 16}, {"", 16}} {
		var b bytes.Buffer
		called := 0
		warmReference("fixture", 57401, &b, func(target time.Duration) (int, [32]time.Duration) {
			if target != 20*time.Millisecond {
				t.Fatal(target)
			}
			var w [32]time.Duration
			for i := range w {
				w[i] = 10
			}
			ok := called < len(spec.outcomes) && spec.outcomes[called] == 'y'
			for i := range 4 {
				w[i] = 11
				if !ok {
					w[i] = 12
				}
			}
			called++
			return 4, w
		})
		if called != spec.want || strings.Count(b.String(), "\n") != 32*called {
			t.Fatal(spec, called)
		}
	}
}
