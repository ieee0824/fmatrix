package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"os"
	"strconv"
	"testing"
)

// The optional fixture test checks every stored byte against Python.
// Standard tests need only the generated static 4 KiB table.
func TestTileAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TILE_AUDIT") != "1" {
		t.Skip("optional left matrix fixtures")
	}
	const path = "../../results/row-order/tiles/"
	load := func(name string) [][]string {
		f, e := os.Open(path + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		rows, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return rows[1:]
	}
	number := func(str string) int {
		v, e := strconv.Atoi(str)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	digest := func(v []byte) string {
		h := sha256.Sum256(v)
		return hex.EncodeToString(h[:])
	}
	cases, plans := load("cases"), load("plans")
	if len(cases) != 42 || len(plans) != 336 {
		t.Fatal("missing fixtures")
	}
	names := []string{"fixed", "sample", "choose", "exact", "scalar", "paired", "ahead", "offsets"}
	total := 0
	for i, r := range cases {
		key, m := r[0], number(r[1])
		raw, e := os.ReadFile("../../build/row-groups-inputs/" + key + ".pmm1")
		end := 64 + m*128 + 512
		if e != nil || len(raw) < end+16*m || digest(raw[64:end]) != r[7] || digest(raw[end:end+16*m]) != r[8] {
			t.Fatal("hash", key)
		}
		a, b := make([]int8, m*128), make([]int8, 512)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		for j := range b {
			b[j] = int8(raw[end-512+j])
		}
		out := make([]int32, 4*m)
		var scratch [tileWords]uint32
		var expect *Tiles
		for j, name := range names {
			p, err := PackTiles(a, m, 128, TileMode(j))
			z := plans[8*i+j]
			if err != nil || z[0] != key || z[1] != name || hex.EncodeToString(p.data[:tileHeader]) != z[2] ||
				p.Bytes() != number(z[7]) || digest(p.data) != z[8] {
				t.Fatal("encoding", key, name, err)
			}
			if name == "choose" {
				expect = p
			}
			if name == "scalar" && !bytes.Equal(expect.data, p.data) {
				t.Fatal("packing paths", key)
			}
			for k := range out {
				out[k] = 0x7fffffff
			}
			if err = p.Mul4(out, b, scratch[:]); err != nil {
				t.Fatal(key, name, err)
			}
			for k, x := range out {
				if x != int32(binary.LittleEndian.Uint32(raw[end+4*k:])) {
					t.Fatal("output", key, name, k)
				}
			}
			total += len(out)
		}
	}
	if total != 9277568 {
		t.Fatal("scope", total)
	}
	t.Log("packed byte checks", len(plans), "scalar outputs", total)
}
