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

	"fmatrix/internal/arbor"
)

func TestCompact512(t *testing.T) {
	for _, m := range []int{1, 31, 32, 33, 255, 256, 257, 519} {
		a := make([]int8, m*128)
		for i := range a {
			if (i % 128) < ((i/128)*61)%129 {
				a[i] = 1
			}
		}
		for _, q := range []int{-1, 0, 3, 256} {
			r, x := batch512Recipe()
			if q < 0 {
				r = arbor.Recipe{}
			}
			x = x[:2*max(q, 0)]
			src, e := collect512(a, m, &r, x, 0)
			if e != nil {
				t.Fatal(e)
			}
			for _, mode := range []Pairs512Mode{PairsSerial, PairsHalf, PairsBatch} {
				ref, e := PackPairs512(a, m, 128, mode, &r, x, 0, len(src.ids))
				if e != nil {
					t.Fatal(e)
				}
				for _, h := range []int{-1, 0, len(src.ids) - 1, len(src.ids), len(src.ids) + 1, 128 * m, 128*m + 1} {
					p, e := PackCompact512(a, m, 128, mode, &r, x, h)
					if e != nil || p.mode != ref.mode || p.m != ref.m || p.start != ref.start ||
						!bytes.Equal(p.data, ref.data) || p.WorkLen4() != ref.WorkLen4() {
						t.Fatal(m, mode, q, h, e)
					}
				}
				last := a[len(a)-1]
				a[len(a)-1] = -1
				if p, e := PackCompact512(a, m, 128, mode, &r, x, 0); e != ErrShape || p != nil {
					t.Fatal("late negative")
				}
				a[len(a)-1] = last
			}
		}
	}
}

func TestCompact512Reject(t *testing.T) {
	r, x := batch512Recipe()
	a := make([]int8, 128)
	for _, v := range []struct {
		m, k  int
		mode  Pairs512Mode
		r     *arbor.Recipe
		extra []byte
	}{
		{0, 128, PairsHalf, &r, x}, {1, 127, PairsHalf, &r, x}, {2, 128, PairsSerial, &r, x},
		{1, 128, PairsFour, &r, x}, {1, 128, PairsBatch, nil, x}, {1, 128, PairsBatch, &arbor.Recipe{}, x},
		{1, 128, PairsHalf, &r, []byte{1, 255}}, {1, 128, PairsHalf, &r, []byte{17, 17}},
		{1, 128, PairsBatch, &r, x[:511]}, {1, 128, PairsSerial, &r, append(x, 0, 1)},
	} {
		if p, e := PackCompact512(a, v.m, v.k, v.mode, v.r, v.extra, 0); e != ErrShape || p != nil {
			t.Fatal(v)
		}
	}
}

// Stored matrices are optional. The hashes, sizes and answers are checked
// before handing the data to packers and their independent stream oracles.
type columnFixture512 struct {
	name          string
	m             int
	r             *arbor.Recipe
	extra         []byte
	before, after int
	a, b          []int8
	answer        []byte
}

func records512(t *testing.T, filename string) []map[string]string {
	t.Helper()
	f, err := os.Open("../../results/row-order/" + filename + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, err := csv.NewReader(f).ReadAll()
	if err != nil || len(raw) < 2 {
		t.Fatal(filename, err)
	}
	rows := make([]map[string]string, 0, len(raw)-1)
	for _, v := range raw[1:] {
		row := make(map[string]string)
		for j, k := range raw[0] {
			row[k] = v[j]
		}
		rows = append(rows, row)
	}
	return rows
}

func digest512(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func fixtures512(t *testing.T, run func(columnFixture512)) {
	t.Helper()
	rows := records512(t, "pairs512/cases")
	if len(rows) != 42 {
		t.Fatal("fixture count")
	}
	for _, row := range rows {
		m, err := strconv.Atoi(row["m"])
		if err != nil || m < 1 || m > 16384 {
			t.Fatal("bad row count", err)
		}
		name := row["case"]
		file, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(file) < at+arbor.Size*arbor.Choices || digest512(file[64:end]) != row["inputs"] ||
			digest512(file[end:end+16*m]) != row["answer"] || digest512(file[at:at+arbor.Size*arbor.Choices]) != row["recipe_sha"] {
			t.Fatal("fixture", name, err)
		}
		raw := make([]int8, 128*m+512)
		for i := range raw {
			raw[i] = int8(file[64+i])
		}
		meta := file[at:]
		size := int(binary.LittleEndian.Uint16(meta[8:]))
		if size > 256 {
			t.Fatal("extra pair count")
		}
		run(columnFixture512{name, m, (*arbor.Recipe)(meta[arbor.Center*arbor.Size:]), meta[10 : 10+2*size],
			int(binary.LittleEndian.Uint32(meta)), int(binary.LittleEndian.Uint32(meta[4:])),
			raw[:128*m], raw[128*m:], file[end : end+16*m]})
	}
}

func (c columnFixture512) check(t *testing.T, tag string, p interface {
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}) {
	t.Helper()
	dst := make([]int32, c.m*4)
	w := make([]uint32, p.WorkLen4())
	for i := range w {
		w[i] = 0xaacc5588
	}
	if e := p.Mul4(dst, c.b, w); e != nil {
		t.Fatal(c.name, tag, e)
	}
	for j, v := range dst {
		if uint32(v) != binary.LittleEndian.Uint32(c.answer[j*4:]) {
			t.Fatal(c.name, tag, j, v)
		}
	}
}

func TestCompact512Audit(t *testing.T) {
	if os.Getenv("FMATRIX_COMPACT512_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	plan := make(map[[2]string]string)
	for _, r := range records512(t, "pairs512/plans") {
		plan[[2]string{r["case"], r["method"]}] = r["sha256"]
	}
	var n int
	var sums [3][2]int
	fixtures512(t, func(c columnFixture512) {
		for i, v := range []struct {
			name string
			mode Pairs512Mode
		}{
			{"serial", PairsSerial}, {"half", PairsHalf}, {"batch", PairsBatch},
		} {
			p, e := PackCompact512(c.a, c.m, 128, v.mode, c.r, c.extra, c.after)
			if e != nil || digest512(p.data) != plan[[2]string{c.name, v.name}] {
				t.Fatal(c.name, v.name, e)
			}
			c.check(t, v.name, p)
			sums[i][0] += p.Bytes()
			sums[i][1] += p.BackingBytes()
			n += 4 * c.m
		}
	})
	if n != 3479088 {
		t.Fatal("output count", n)
	}
	t.Log("checked", n, "components, used and reserved", sums)
}
