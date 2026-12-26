// Worksweep reads armprobe cache-line runs. One output record per interval.
// Fields: index, run count, floor reads, floor writes, then read/write
// misses in increasing order of shift (0..127 lines).
package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"

	"fmatrix/internal/l1sets"
)

const (
	start = 0x0e000000 / 32
	end   = 0x10000000 / 32
	store = uint32(1) << 31
)

// Replay the literal shifted addresses in a single cache. This path shares
// neither per-region history nor replacement code with the all-offset path.
func slow(v []uint32, shift uint32) [2]uint32 {
	var cache [128][4]uint32
	var miss [2]uint32
	for _, x := range v {
		l := x &^ store
		if l >= start && l < end {
			l += shift
		}
		set := &cache[l%128]
		tag := l + 1
		switch tag {
		case set[0]:
			continue
		case set[1]:
			set[1] = set[0]
		case set[2]:
			set[2], set[1] = set[1], set[0]
		default:
			if set[3] != tag {
				miss[x>>31]++
			}
			set[3], set[2], set[1] = set[2], set[1], set[0]
		}
		set[0] = tag
	}
	return miss
}

func run(in io.Reader, out io.Writer, verify bool) error {
	var s l1sets.Sweep
	b := make([]byte, 1<<18)
	var trace []uint32
	interval, seen := 0, 0
	for {
		n, err := io.ReadFull(in, b)
		if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
			return err
		}
		if n%4 != 0 {
			return fmt.Errorf("truncated word in interval %d", interval)
		}
		for i := 0; i < n; i += 4 {
			x := binary.LittleEndian.Uint32(b[i : i+4])
			if x != ^uint32(0) {
				line := x &^ store
				if line >= 1<<27 || line >= end-127 && line < end {
					return fmt.Errorf("unsafe simulated address %#x", x)
				}
				pool := 0
				if line >= start && line < end {
					pool = 1
				}
				s.Touch(line, pool, int(x>>31))
				seen++
				if verify {
					trace = append(trace, x)
				}
				continue
			}
			p := &s.Counts
			fmt.Fprintf(out, "%d,%d,%d,%d", interval, seen, p.Floor[0], p.Floor[1])
			for offset := 0; offset < l1sets.Sets; offset++ {
				c := [2]uint32{p.Floor[0] + p.Extra[0][offset], p.Floor[1] + p.Extra[1][offset]}
				if verify {
					if d := slow(trace, uint32(offset)); d != c {
						return fmt.Errorf("interval %d at +%d lines: sweep %v != direct %v", interval, offset, c, d)
					}
				}
				fmt.Fprintf(out, ",%d,%d", c[0], c[1])
			}
			fmt.Fprintln(out)
			interval++
			s = l1sets.Sweep{}
			seen = 0
			trace = trace[:0]
		}
		if err != nil {
			if seen != 0 || interval == 0 {
				return fmt.Errorf("missing interval end")
			}
			return nil
		}
	}
}

func main() {
	runtime.GOMAXPROCS(1)
	verify := flag.Bool("verify", false, "replay every offset separately as a cross-check")
	flag.Parse()
	out := bufio.NewWriter(os.Stdout)
	if err := run(os.Stdin, out, *verify); err != nil {
		log.Fatal(err)
	}
	if err := out.Flush(); err != nil {
		log.Fatal(err)
	}
}
