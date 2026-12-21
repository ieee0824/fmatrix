package main

import (
	"bytes"
	matrixinput "fmatrix/internal/fixture"
	"hash/crc32"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func TestCacheMethods(t *testing.T) {
	const m, k, n = 131, 129, 69
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, uint64(m*k+n))))
	x := problem{a, b, m, k, n, 64, 32}
	for i, name := range cacheMethods {
		id := modes[name]
		if id != uint32(61+i) || minimumVersion(name) != 30 || panelResult(id) != strings.Contains(name, "-panel") {
			t.Fatal(name, id)
		}
		base := "patch16-combined"
		if strings.HasPrefix(name, "patch8-") {
			base = "patch8-combined"
		}
		req, left, ok := x.encode(name, 1)
		original, other, valid := x.encode(base, 1)
		if !ok || !valid || left != other || !bytes.Equal(req[4:], original[4:]) || word(req, 0) != id {
			t.Fatal(name, ok, valid, left, other)
		}
		desc, err := leftOf(req, 5)
		if err != nil || desc.end != 24+left {
			t.Fatal(name, desc, err)
		}
		encoded, choice, ok := tileEncoder(a, m, k, name, 30).encode(x)
		if !ok || choice != name || !bytes.Equal(encoded, req) {
			t.Fatal(name, "tile encoder")
		}
		if _, _, ok = x.chooseFor(name, 29); ok {
			t.Fatal(name, "accepted by a v29 planner")
		}
	}
}

func orderedPanels(m, n int) (wire, rows []byte, sum uint32) {
	rows = make([]byte, 4*m*n)
	for j := 0; j < n; j += 8 {
		for i := range m {
			for q := j; q < min(j+8, n); q++ {
				p := i*n + q
				u := uint32(0x80000000 + int64(p)*587)
				wire = le.AppendUint32(wire, u)
				le.PutUint32(rows[4*p:], u)
				sum = sum*31 + u
			}
		}
	}
	return
}

func TestPutPanels(t *testing.T) {
	for _, m := range []int{1, 2, 7, 31} {
		for n := 1; n <= 33; n++ {
			wire, rows, want := orderedPanels(m, n)
			for _, step := range []int{4, 12, 28, 32, 60, 68, 120, 252, 516} {
				dst := make([]byte, len(rows))
				var sum uint32
				var err error
				for start := 0; start < len(dst); start += step {
					sum, err = putPanels(dst, m, n, start, wire[start:min(start+step, len(wire))], sum)
					if err != nil {
						t.Fatal(err)
					}
				}
				if sum != want || !bytes.Equal(dst, rows) {
					t.Fatal(m, n, step)
				}
			}
			header := append(words(1, 1, want, 30), wire...)
			dst, err := normalizePanels(header, m, n)
			if err != nil || !bytes.Equal(dst[16:], rows) {
				t.Fatal(m, n, err)
			}
			for _, pos := range []int{8, 12, 16, len(header) - 1} {
				bad := bytes.Clone(header)
				bad[pos] ^= 2
				if _, err = normalizePanels(bad, m, n); err == nil {
					t.Fatal("accepted damage", pos)
				}
			}
		}
	}
	dst := make([]byte, 76)
	for _, pos := range []int{-4, 1, 72, 76, 80} {
		if _, err := putPanels(dst, 1, 19, pos, dst[:8], 0); err == nil {
			t.Fatal(pos)
		}
	}
}

// Force a fragment boundary within the short last panel and force both
// raw and result-codec framing. Each word is unique, even across chunks.
func TestStreamPanelBoundary(t *testing.T) {
	old, oldProgress := *packOutput, *progress
	defer func() { *packOutput = old; *progress = oldProgress }()
	*progress = false
	const m, n = 1961, 67
	wire, rows, sum := orderedPanels(m, n)
	req := words(69, m, 23, n, 1, 0)
	id := crc32.ChecksumIEEE(req)
	for _, compressed := range []bool{false, true} {
		*packOutput = compressed
		for _, version := range []uint32{29, 30} {
			for _, wrong := range []uint32{0, 1} {
				packets := [][]byte{words(id, uint32(len(req))), words(77, 1, sum^wrong, version, m*n*4, id)}
				for pos := 0; pos < len(wire); pos += 512 << 10 {
					part := wire[pos:min(pos+(512<<10), len(wire))]
					header := words(id, uint32(pos))
					if compressed {
						header = append(header, words(uint32(len(part)), 0)...)
					}
					packets = append(packets, append(header, part...))
				}
				port := fakeReplies(packets...)
				reply, err := new(transferTimes).bulkProduct(port, req, m*n, time.Second)
				if (err == nil) != (version == 30 && wrong == 0) || err == nil && !bytes.Equal(reply[16:], rows) {
					t.Fatal(compressed, version, wrong, err)
				}
			}
		}
	}
}
