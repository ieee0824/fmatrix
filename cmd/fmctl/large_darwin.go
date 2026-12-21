package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Large tests generate the same input on the Pi for each method and
// compare the result checksums. The device verifies two projections too.
func large(p io.ReadWriter) error {
	if *vocab < 1 || *vocab > 16 || *vocab&(*vocab-1) != 0 || *span < 1 || *span > 128 || *rounds < 1 || *seed == 0 || *seed > 1<<32-1 {
		return fmt.Errorf("bad large options")
	}
	fmt.Print("utc,n,vocab,span,seed,round,order,method,generate_us,encode_us,multiply_us,roundtrip_us,left_bytes,checksum,version")
	if *pmu {
		fmt.Print(",cycle_ticks,cycles_per_tick,l1d_access,l1d_miss,overflow,midr,cache_type,pmu_segments")
	}
	fmt.Println()
	names := []string{"vfp", "literal", "scaled", "fused", "stripe", "literal-fused", "packed", "row16", "literal-row16", "scalar4", "vector4", "vector4-w16", "vector4-w32", "vector4-w64", "vector4-w32h16", "vector4-w32h128", "scalar4-w32"}
	selected, err := selection(names, "vfp,literal,scaled")
	if err != nil {
		return err
	}
	rng := rand.New(rand.NewPCG(*seed, 97))
	for _, str := range strings.Split(*shapes, ",") {
		n, e := strconv.Atoi(str)
		if e != nil || n < 4 || n > 4096 {
			return fmt.Errorf("size must be 4..4096")
		}
		var checksum uint32
		order := slices.Clone(selected)
		for round := 0; round < *rounds; round++ {
			if round%2 == 0 {
				rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			} else {
				slices.Reverse(order)
			}
			for pos, mode := range order {
				// Leave one CDC polling interval between separate short requests.
				time.Sleep(6 * time.Millisecond)
				// Include time for generation, verification and a conservative compute margin.
				terms := n * n * n
				if mode > 0 && mode != 4 && mode != 6 && mode < 9 {
					terms = min(terms, n*n*((n+*span-1) / *span)*(*vocab*8+12))
				}
				readLimit = 4*time.Second + time.Duration(terms)*12*time.Nanosecond + time.Duration(n*n)*600*time.Nanosecond
				fmt.Fprintf(os.Stderr, "%s n=%d round=%d method=%s\n", time.Now().UTC().Format(time.RFC3339), n, round, names[mode])
				id, expected := uint32(mode), 32
				if *pmu {
					id |= 1 << 31
					expected = 76
				}
				t := time.Now()
				r, e := retryProduct(p, words(8, uint32(n), id, uint32(*seed), uint32(*vocab), uint32(*span)))
				elapsed := time.Since(t)
				if e != nil {
					return e
				}
				if len(r) != expected || int(word(r, 6)) != n || int(word(r, 7)) != mode {
					return fmt.Errorf("unexpected large response")
				}
				extra := ""
				if *pmu {
					extra, e = decodeLargeCounters(r, n)
					if e != nil {
						return e
					}
				}
				if round == 0 && pos == 0 {
					checksum = word(r, 2)
				}
				if word(r, 2) != checksum {
					return fmt.Errorf("different result: %08x vs %08x", word(r, 2), checksum)
				}
				fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%08x,%d%s\n", time.Now().UTC().Format(time.RFC3339Nano), n, *vocab, *span, *seed, round, pos, names[mode], word(r, 5), word(r, 1), word(r, 0), elapsed.Microseconds(), word(r, 4), checksum, word(r, 3), extra)
			}
		}
	}
	return nil
}

// Each ARM event total is sent as a low word and a separate carry word.
// Only the cycle count is scaled, and an overflow invalidates just that event.
func decodeLargeCounters(r []byte, n int) (string, error) {
	if len(r) != 76 {
		return "", fmt.Errorf("bad large counter response length")
	}
	div := uint32(1)
	if n >= 1024 {
		div = 64
	}
	if word(r, 18) == 0 || word(r, 3) < 24 || word(r, 9) != div || word(r, 12)&^0x700 != 0 || word(r, 13)&0xff00fff0 != 0x4100b760 {
		return "", fmt.Errorf("invalid ARM1176 counters for large")
	}
	count := func(lo, hi int) uint64 { return uint64(word(r, hi))<<32 | uint64(word(r, lo)) }
	return fmt.Sprintf(",%d,%d,%d,%d,%d,%08x,%08x,%d", count(8, 15), word(r, 9), count(10, 16), count(11, 17), word(r, 12), word(r, 13), word(r, 14), word(r, 18)), nil
}
