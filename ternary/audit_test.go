package ternary

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

// The PMM1 frames are generated locally. The checksums, shapes and
// independent instruction formulas are retained in the repository.
func TestArchive(t *testing.T) {
	if os.Getenv("FMATRIX_TERNARY_AUDIT") != "1" {
		t.Skip("requires local narrow and bipolar frames")
	}
	num := func(s string) int {
		n, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return n
	}
	csvRows := func(path string) [][]string {
		f, err := os.Open("../results/row-order/" + path + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows[1:]
	}
	type price struct{ left, table, ops int }
	prices := map[[2]string]price{}
	for _, family := range []string{"book", "hold", "bipolar"} {
		name := family + "/plans"
		if family == "bipolar" {
			name = "bipolar/book"
		}
		for _, r := range csvRows(name) {
			if r[1] == "lut2" || r[1] == "lut4" || r[1] == "lut4dual" {
				prices[[2]string{r[0], r[1]}] = price{num(r[7]), num(r[8]), 0}
			}
		}
	}
	for _, family := range []string{"gray", "narrow", "bipolar"} {
		i := 4
		if family == "gray" {
			i = 7
		}
		for _, r := range csvRows(family + "/plans") {
			k := [2]string{r[0], r[1]}
			p := price{num(r[2]), num(r[3]), num(r[i])}
			if q, ok := prices[k]; ok && q != p {
				t.Fatal("independent prices disagree", k, p, q)
			}
			prices[k] = p
		}
	}
	alias := map[string]string{"plain2": "tile2", "plain4": "tile4", "pdual2": "tdual2", "pdual4": "tdual4"}
	signed := func(b []byte) []int8 {
		a := make([]int8, len(b))
		for i, x := range b {
			a[i] = int8(x)
		}
		return a
	}
	joined := make([]int8, 509*256)
	mnist := make([]int8, 509*129)
	var s searcher
	for _, family := range []string{"narrow", "bipolar"} {
		rows := csvRows(family + "/cases")
		if family == "narrow" && len(rows) != 56 || family == "bipolar" && len(rows) != 26 {
			t.Fatal("cohort", family, len(rows))
		}
		var programs, outputs, footprints, costs int
		for _, r := range rows {
			id, m := r[0], num(r[2])
			frame, err := os.ReadFile("../build/row-groups-inputs/" + id + ".pmm1")
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(frame)) != r[13] || num(r[3]) != 128 {
				t.Fatal(id, err)
			}
			end := 64 + 128*m
			a, b, y := signed(frame[64:end]), signed(frame[end:end+512]), frame[end+512:end+512+16*m]
			if id == "book-corpus-mnist-2" {
				for i := range m {
					copy(mnist[i*129:], a[128*i:128*i+128])
					mnist[i*129+128] = int8(i%3) - 1
				}
			}
			if id == "book-corpus-uci-connect" || id == "book-middle-509" {
				col := 0
				if id == "book-middle-509" {
					col = 128
				}
				for i := range m {
					copy(joined[i*256+col:], a[128*i:128*i+128])
				}
			}
			dst := make([]int32, 4*m)
			work := make([]uint32, 1024)
			err = s.enumerate(a, m, Options{Strategy: Pooled, TableBytes: 4096}, func(c candidate) {
				name := c.method
				if target := alias[name]; target != "" {
					name = target
				}
				if p, ok := prices[[2]string{id, name}]; ok {
					if c.size != p.left || c.table != p.table || p.ops > 0 && p.ops != c.price {
						t.Fatal(id, name, "archive", p, "candidate", price{c.size, c.table, c.price})
					}
					footprints++
					if p.ops > 0 {
						costs++
					}
				} else if family == "narrow" && !(name == "signs42" || name == "signs44" || name == "signs672" || name == "signs674") {
					t.Fatal(id, "missing price", name)
				}
				block, err := c.pack(a, m)
				if err != nil {
					t.Fatal(id, name, err)
				}
				if block.plan.BackingBytes() != c.size {
					t.Fatal(id, name, "backing")
				}
				for i := range dst {
					dst[i] = 0x789abcde
				}
				if err = block.plan.Mul4(dst, b, work[:c.table/4]); err != nil {
					t.Fatal(id, name, err)
				}
				for i, v := range dst {
					if v != int32(binary.LittleEndian.Uint32(y[4*i:])) {
						t.Fatal(id, name, "product", i)
					}
				}
				programs++
				outputs += len(dst)
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Log(family, "cases", len(rows), "programs", programs, "archived footprints", footprints, "archived costs", costs, "outputs", outputs)
	}
	// One input can free enough bytes to use a strictly faster predicted
	// method on the other. Exercise the actual product at the join.
	for _, mode := range []Strategy{Reuse, Pooled} {
		o := Options{Strategy: mode}
		p, err := Pack(joined, 509, 256, o)
		if err != nil {
			t.Fatal(err)
		}
		layout(t, p, o)
		left, _ := p.Tile(0)
		right, _ := p.Tile(1)
		t.Log(mode, left, right, p.size, p.cost)
		if !p.exact || mode == Reuse && p.cost != 95065 || mode == Pooled && (p.cost != 82481 || p.size != 32509 || left.Method != "bytedual2" || right.Method != "plain4") {
			t.Fatal("pair", left, right, p.size, p.cost)
		}
		for _, n := range []int{1, 4, 5} {
			product(t, p, joined, n)
		}
	}
	wider := make([]int8, 509*257)
	for i := range 509 {
		copy(wider[257*i:], joined[256*i:256*(i+1)])
	}
	for _, q := range []struct {
		x    int8
		cost int64
		size int
	}{{0, 81422, 32709}, {-1, 81422, 32811}} {
		wider[256] = q.x
		p, e := Pack(wider, 509, 257, Options{Strategy: Pooled})
		if e != nil {
			t.Fatal(e)
		}
		t.Log("last column", q.x, p.size, p.cost)
		if !p.exact || p.size != q.size || p.cost != q.cost {
			t.Fatal(q, p.size, p.cost)
		}
		product(t, p, wider, 5)
	}
	// Under a 2 KiB table cap this full panel needs 388 extra bytes.
	// At two bits per coefficient the final column only releases 381.
	for _, q := range []struct {
		strategy Strategy
		ops      int64
		size     int
		method   string
	}{
		{Reuse, 50895, 9638, "byte2"}, {Pooled, 39739, 16778, "plain2"},
	} {
		o := Options{Strategy: q.strategy, TableBytes: 2048}
		p, e := Pack(mnist, 509, 129, o)
		if e != nil {
			t.Fatal(e)
		}
		layout(t, p, o)
		h, _ := p.Tile(0)
		t.Log("mnist-2", q.strategy, p.size, p.cost, h)
		if !p.exact || p.size != q.size || p.cost != q.ops || h.Method != q.method {
			t.Fatal(q, p.size, p.cost, h)
		}
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10} {
			product(t, p, mnist, n)
		}
	}
	for k := 258; k <= 259; k++ {
		a := values(k*509, true, 2099)
		for i := range 509 {
			copy(a[i*k:], joined[i*256:(i+1)*256])
		}
		p, e := Pack(a, 509, k, Options{Strategy: Pooled})
		if e != nil {
			t.Fatal(e)
		}
		want := 32709 + map[int]int{258: 255, 259: 319}[k]
		if !p.exact || p.cost != 81422 || p.Bytes() != want {
			t.Fatal(k, p.size, p.cost, want)
		}
		product(t, p, a, 9)
	}
}
