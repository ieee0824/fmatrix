package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

var progress = flag.Bool("progress", false, "show mul phases on stderr without sending any extra USB requests")

// Progress is entirely local. During a multiplication the Pi cannot reply
// to a status request until it finishes the current product.
func phase(format string, args ...any) {
	if *progress {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

type stageProgress struct {
	out         io.Writer
	name        string
	total, next int
}

func stage(name string, total int) stageProgress {
	if !*progress {
		return stageProgress{}
	}
	return stageProgress{os.Stderr, name, total, 1}
}

// Report at most ten times, even if fragments and rows are small.
func (s *stageProgress) advance(done int) {
	if s.out == nil || s.total <= 0 || done > s.total || done*10 < s.next*s.total {
		return
	}
	s.next = done*10/s.total + 1
	fmt.Fprintf(s.out, "%s %d%% (%d/%d)\n", s.name, done*100/s.total, done, s.total)
}
