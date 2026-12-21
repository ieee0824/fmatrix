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
	fmt.Println("utc,n,vocab,span,seed,round,order,method,generate_us,encode_us,multiply_us,roundtrip_us,left_bytes,checksum,version")
	names := []string{"vfp", "literal", "scaled", "fused", "stripe", "literal-fused", "packed", "row16", "literal-row16"}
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
				if mode > 0 && mode != 4 && mode != 6 {
					terms = min(terms, n*n*((n+*span-1) / *span)*(*vocab*8+12))
				}
				readLimit = 4*time.Second + time.Duration(terms)*12*time.Nanosecond + time.Duration(n*n)*600*time.Nanosecond
				fmt.Fprintf(os.Stderr, "%s n=%d round=%d method=%s\n", time.Now().UTC().Format(time.RFC3339), n, round, names[mode])
				t := time.Now()
				r, e := retryProduct(p, words(8, uint32(n), uint32(mode), uint32(*seed), uint32(*vocab), uint32(*span)))
				elapsed := time.Since(t)
				if e != nil {
					return e
				}
				if len(r) != 32 || int(word(r, 6)) != n || int(word(r, 7)) != mode {
					return fmt.Errorf("unexpected large response")
				}
				if round == 0 && pos == 0 {
					checksum = word(r, 2)
				}
				if word(r, 2) != checksum {
					return fmt.Errorf("different result: %08x vs %08x", word(r, 2), checksum)
				}
				fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%08x,%d\n", time.Now().UTC().Format(time.RFC3339Nano), n, *vocab, *span, *seed, round, pos, names[mode], word(r, 5), word(r, 1), word(r, 0), elapsed.Microseconds(), word(r, 4), checksum, word(r, 3))
			}
		}
	}
	return nil
}
