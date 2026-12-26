// Command readcache replays unabridged ARM line references. Every access
// is a little-endian uint32. The high bit denotes a store. UINT32_MAX
// delimits products. Each interval starts with an empty data cache.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"os"
	"runtime"
)

const (
	workStart = 0x0e000000 / 32
	workEnd   = 0x10000000 / 32
	store     = uint32(1) << 31
	sets      = 128
)

type policy int

const (
	writeLRU policy = iota
	readLRU
	roundVictim
	roundFill
	randomVictim
)

var modes = []struct {
	name  string
	seeds int
}{
	{"write-lru", 1}, {"read-lru", 1}, {"round-victim", 4}, {"round-fill", 4}, {"random", 8},
}

type counts struct{ read, write, work uint32 }

func replay(trace []uint32, mode policy, seed, shift uint32) counts {
	var tags [sets][4]uint32
	var result counts
	next := seed
	rng := rand.NewPCG(uint64(seed+1), 1176)
	for _, access := range trace {
		line := access &^ store
		isWork := line >= workStart && line < workEnd
		if isWork {
			line += shift
		}
		tag := line + 1
		set := &tags[line%sets]
		way := 4
		switch tag {
		case set[0]:
			continue
		case set[1]:
			way = 1
		case set[2]:
			way = 2
		case set[3]:
			way = 3
		}
		if way < 4 {
			if mode <= readLRU {
				copy(set[1:way+1], set[:way])
				set[0] = tag
			}
			continue
		}
		if access&store != 0 {
			result.write++
			if mode != writeLRU {
				continue
			}
		} else {
			result.read++
			if isWork {
				result.work++
			}
		}
		if mode <= readLRU {
			set[3], set[2], set[1], set[0] = set[2], set[1], set[0], tag
			continue
		}
		// The lowest-numbered invalid way wins. The RR pointer is
		// shared by every set. Bracket its unspecified fill advance.
		victim := 0
		for victim < 4 && set[victim] != 0 {
			victim++
		}
		if victim == 4 {
			if mode == randomVictim {
				victim = int(rng.Uint64() >> 62)
			} else {
				victim = int(next & 3)
				next++
			}
		} else if mode == roundFill {
			next++
		}
		set[victim] = tag
	}
	return result
}

func run(in io.Reader, out io.Writer) error {
	inbuf := bufio.NewReaderSize(in, 1<<18)
	var trace []uint32
	interval := 0
	for {
		var w [4]byte
		_, err := io.ReadFull(inbuf, w[:])
		if err == io.EOF && interval > 0 && len(trace) == 0 {
			return nil
		}
		if err != nil {
			return fmt.Errorf("incomplete trace %d: %w", interval, err)
		}
		x := binary.LittleEndian.Uint32(w[:])
		if x != ^uint32(0) {
			line := x &^ store
			if line >= 1<<27 || line >= workEnd-127 && line < workEnd {
				return fmt.Errorf("bad line %d", line)
			}
			trace = append(trace, x)
			continue
		}
		if len(trace) == 0 {
			return fmt.Errorf("empty trace %d", interval)
		}
		for mode, info := range modes {
			for seed := range info.seeds {
				for shift := range sets {
					result := replay(trace, policy(mode), uint32(seed), uint32(shift))
					if _, err := fmt.Fprintf(out, "%d,%s,%d,%d,%d,%d,%d\n", interval, info.name, seed, shift, result.read, result.write, result.work); err != nil {
						return err
					}
				}
			}
		}
		interval++
		trace = trace[:0]
	}
}

func main() {
	runtime.GOMAXPROCS(1)
	out := bufio.NewWriter(os.Stdout)
	if err := run(os.Stdin, out); err != nil {
		log.Fatal(err)
	}
	if err := out.Flush(); err != nil {
		log.Fatal(err)
	}
}
