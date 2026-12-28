//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"math/bits"
	"os"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
)

type reclaimMaskStats struct {
	cases, active, blocks, calls, commands, hits, last, aliases int
	before, after, queued                                       int
}

// Check all stored prefixes against an independent one-row interpreter.
// The old dictionary is reconstructed straight from the original binary
// input. Positions are 1-based throughout, with no bit-plane operations.
func TestReclaimMasksAudit(t *testing.T) {
	if os.Getenv("FMATRIX_RECLAIM_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	read := func(path string) [][]string {
		f, err := os.Open("../../results/row-order/" + path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil || len(rows) != 43 {
			t.Fatal("cases", path, len(rows), err)
		}
		return rows[1:]
	}
	number := func(s string) int {
		n, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(s, e)
		}
		return n
	}
	digest := func(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
	raw, programs := read("pairs512/cases.csv"), read("reclaim/programs.csv")
	h := sha256.New()
	var stats [5]reclaimMaskStats
	for ix, c := range raw {
		p := programs[ix]
		program, err := hex.DecodeString(p[5])
		if err != nil || p[1] != c[0] || p[0] != "reclaim-"+c[14] || len(program) != 3*number(p[4]) || len(program) > 3*254 {
			t.Fatal("label", c[0], err)
		}
		h.Write(program)
		m := number(c[1])
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c[0] + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(frame) < at+arbor.Choices*arbor.Size || digest(frame[64:end]) != c[7] ||
			digest(frame[at:at+arbor.Choices*arbor.Size]) != c[15] {
			t.Fatal("fixture", c[0], err)
		}
		r := (*arbor.Recipe)(frame[at+arbor.Center*arbor.Size:])
		if !r.Valid(128, arbor.Center) || len(program) != 0 && r.Count() != 127 {
			t.Fatal("invalid old recipe", c[0])
		}
		var used [256]bool
		var aliases [254]bool
		for j := 0; j < len(program); j += 3 {
			x, y, z := program[j], program[j+1], program[j+2]
			if x == 0 || x >= y || z == 0 || used[x] || used[y] || used[z] {
				t.Fatal("structure", c[0], j)
			}
			used[z] = true
			aliases[j/3] = x == z || y == z
			// Each old user on its own is a conflict on a miss at
			// exactly this instruction. It must never be ignored.
			var b sproutBlock
			b.mask[z-1] = 0x80000001
			if b.reclaimConflictsGo(program) != 0x80000001 {
				t.Fatal("isolated transfer", c[0], j)
			}
		}
		band := 3
		switch c[9] {
		case "public":
			band = 0
		case "columns":
			band = 1
		case "piece1", "piece2", "piece4", "piece8":
			band = 2
		}
		a := make([]int8, 128*m)
		for j := range a {
			a[j] = int8(frame[64+j])
		}
		before, after := 0, 0
		for _, s := range []*reclaimMaskStats{&stats[band], &stats[4]} {
			s.cases++
			s.queued += len(program) / 3
			if len(program) != 0 {
				s.active++
			}
		}
		for i := 0; i < m; i += 32 {
			n := min(32, m-i)
			var want [255]uint32
			var active [254]bool
			for j := range n {
				var live [256]bool
				for k, v := range a[(i+j)*128 : (i+j+1)*128] {
					live[k+1] = (v == 1) != r.Flipped(k)
				}
				for k := range r.Count() {
					x, y := r.Pair(k)
					if live[x+1] && live[y+1] {
						live[x+1], live[y+1], live[k+129] = false, false, true
					}
				}
				for _, v := range live {
					if v {
						before++
					}
				}
				for k := 0; k < len(program); k += 3 {
					x, y, z := program[k], program[k+1], program[k+2]
					chosen := live[x] && live[y]
					if chosen {
						live[x], live[y] = false, false
						active[k/3] = true
					}
					if live[z] {
						t.Fatal("scalar conflict", c[0], i+j, k)
					}
					live[z] = chosen
				}
				for id, v := range live[1:] {
					if v {
						want[id] |= 1 << j
					}
				}
			}
			var b sproutBlock
			b.mask[255] = 0x12488421
			if !b.sproutBuild(a[128*i:], n, SproutSized, r) || !b.reclaimMasks(program) || b.mask[255] != 0x12488421 {
				t.Fatal("rejected", c[0], i)
			}
			for id, v := range want {
				if b.mask[id] != v {
					t.Fatal("slot", c[0], i, id+1, b.mask[id], v)
				}
				after += bits.OnesCount32(v)
			}
			for _, s := range []*reclaimMaskStats{&stats[band], &stats[4]} {
				s.blocks++
				if len(program) == 0 {
					continue
				}
				s.calls++
				s.commands += len(program) / 3
				for j, hit := range active[:len(program)/3] {
					if hit {
						s.hits++
						if aliases[j] {
							s.aliases++
						}
						if j == len(program)/3-1 {
							s.last++
						}
					}
				}
			}
		}
		if before != number(p[2]) || after != number(p[3]) || before != number(c[17]) {
			t.Fatal("count", c[0], before, after)
		}
		for _, s := range []*reclaimMaskStats{&stats[band], &stats[4]} {
			s.before += before
			s.after += after
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != "48a438a13582ee2b4e921214d84c09b38d61cdde7042673cef87175fe25b4861" ||
		stats[4].queued != 1211 || stats[4].before != 2315302 || stats[4].after != 2193227 {
		t.Fatal("different fixture set", stats[4])
	}
	for i, s := range stats {
		t.Log([]string{"public", "columns", "piece", "other", "all"}[i], "cases", s.cases, "active", s.active, "stored", s.queued, "before", s.before, "after", s.after,
			"blocks", s.blocks, "calls", s.calls, "instructions", s.commands, "hits", s.hits, "last", s.last, "aliases", s.aliases,
			"branch", 7*s.calls+11*s.commands+5*s.hits+s.last, "fixed", 7*s.calls+15*s.commands)
	}
}
