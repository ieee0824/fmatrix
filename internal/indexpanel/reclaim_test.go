package indexpanel

import (
	"bytes"
	"encoding/hex"
	"os"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
)

func TestReclaimReject(t *testing.T) {
	r, _ := batch512Recipe()
	a := make([]int8, 128*33)
	a[0], a[1] = 1, 1
	a[32*128+2] = 1 // z=3 is live only in a block with no pair hit.
	for _, program := range [][]byte{
		{1}, {1, 2}, {0, 2, 3}, {1, 2, 0}, {3, 2, 1}, {1, 1, 3}, {1, 2, 3},
		{1, 2, 255, 2, 255, 4}, {1, 2, 255, 4, 5, 255}, {1, 2, 1, 1, 2, 3},
		{127, 129, 3}, // Column 126 is already in old pair 129.
		make([]byte, 3*255),
	} {
		for mode := ReclaimFour; mode <= ReclaimPack; mode++ {
			if p, e := PackReclaim(a, 33, 128, mode, &r, program, 0); e != ErrShape || p != nil {
				t.Fatal(mode, program, e)
			}
		}
	}
	for _, v := range []struct {
		m, k int
		mode ReclaimMode
		rec  *arbor.Recipe
		prog []byte
	}{
		{0, 128, 0, &r, nil}, {32, 128, 0, &r, nil}, {34, 128, 0, &r, nil}, {33, 127, 0, &r, nil},
		{33, 128, ReclaimPack + 1, &r, nil}, {33, 128, 0, nil, nil}, {33, 128, 0, &arbor.Recipe{}, []byte{1, 2, 1}},
	} {
		if p, e := PackReclaim(a, v.m, v.k, v.mode, v.rec, v.prog, 0); e != ErrShape || p != nil {
			t.Fatal(v, e)
		}
	}
	bad := r
	bad[20], bad[21] = 126, 128 // Valid IDs, overlapping children.
	if !bad.Valid(128, arbor.Center) || validReclaim(&bad, nil) {
		t.Fatal("old support check")
	}
	a[len(a)-1] = 2
	for mode := ReclaimFour; mode <= ReclaimPack; mode++ {
		if p, e := PackReclaim(a, 33, 128, mode, &r, nil, 0); e != ErrShape || p != nil {
			t.Fatal(mode, e)
		}
	}
}

func TestReclaimLayouts(t *testing.T) {
	for _, q := range []struct {
		m       int
		program []byte
	}{
		{1, nil}, {31, []byte{1, 2, 1}}, {32, []byte{1, 2, 2}}, {33, []byte{1, 2, 255}},
		{255, nil}, {256, nil}, {257, []byte{1, 2, 255, 3, 4, 254}}, {513, nil},
	} {
		r, _ := batch512Recipe()
		if len(q.program) == 0 {
			r = arbor.Recipe{}
		}
		m := q.m
		a := make([]int8, 128*m)
		b := make([]int8, 512)
		for j := range b {
			b[j] = int8(127 - j*53)
		}
		dense := make([]int32, 4*m)
		for i := range m {
			width := (i*83 + 7) % 129
			for j := range width {
				a[128*i+j] = 1
				for k := range 4 {
					dense[4*i+k] += int32(b[4*j+k])
				}
			}
		}
		ids, _ := fourFast512Reference(t, a, m, &r, q.program)
		for mode := ReclaimFour; mode <= ReclaimPack; mode++ {
			var encoded []byte
			for _, hint := range []int{len(ids.ids), 0, 1, -1, m * 128, m*128 + 1} {
				p, err := PackReclaim(a, m, 128, mode, &r, q.program, hint)
				if err != nil || p.WorkLen4() > 512 || p.Bytes() > p.BackingBytes() || p.start%4 != 0 {
					t.Fatal(mode, m, hint, err)
				}
				if encoded == nil {
					encoded = p.data
				} else if !bytes.Equal(p.data, encoded) {
					t.Fatal("changed reservation")
				}
				dst, w := make([]int32, m*4+2), make([]uint32, p.WorkLen4()+2)
				dst[0], dst[1+m*4] = 981, -466
				w[0], w[len(w)-1] = 99, 123
				if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst[1:1+m*4], b[:511], w) != ErrShape ||
					p.Mul4(dst[1:1+m*4], b, w[3:]) != ErrShape {
					t.Fatal("short buffer")
				}
				if p.Mul4(dst[1:1+m*4], b, w[1:len(w)-1]) != nil || dst[0] != 981 || dst[m*4+1] != -466 || w[0] != 99 || w[len(w)-1] != 123 {
					t.Fatal("guard")
				}
				for j, v := range dense {
					if dst[1+j] != v {
						t.Fatal(m, mode, hint, j)
					}
				}
			}
		}
	}
}

func TestReclaimAllLayouts(t *testing.T) {
	if os.Getenv("FMATRIX_RECLAIM_AUDIT") != "1" {
		t.Skip("optional stored fixtures")
	}
	records := records512(t, "reclaim/programs")
	plans := make(map[[2]string]string)
	for _, r := range records512(t, "reclaim/plans") {
		plans[[2]string{r["case"], r["method"]}] = r["sha256"]
	}
	names := [2][5]string{
		{"four", "old3", "oldtop", "old4top", "pack-old"},
		{"reuse4", "reuse3", "top3", "top4", "pack-reuse"},
	}
	var checked, used int
	var lengths [2][5]int
	fixtures512(t, func(c columnFixture512) {
		rec := records[used]
		used++
		program, e := hex.DecodeString(rec["hex"])
		if e != nil || rec["source"] != c.name {
			t.Fatal(e, c.name)
		}
		got, before, after, ok := arbor.ReclaimPrefix(c.a, c.m, c.r, c.extra)
		if !ok || !bytes.Equal(program, got) || before != c.before || strconv.Itoa(after) != rec["after"] {
			t.Fatal("host prefix", c.name)
		}
		for j, list := range [][]byte{nil, program} {
			hint := []int{before, after}[j]
			base := 18 + 2*c.r.Count()
			var standard []byte
			for mode := ReclaimFour; mode <= ReclaimPack; mode++ {
				p, e := PackReclaim(c.a, c.m, 128, mode, c.r, list, hint)
				if e != nil || p.WorkLen4() > 512 || p.start != (base+len(list)+3)&^3 ||
					!bytes.Equal(p.data[base:base+len(list)], list) {
					t.Fatal("framing", c.name, mode, e)
				}
				if mode == ReclaimFour {
					standard = p.data
				}
				if mode == ReclaimPack && !bytes.Equal(p.data, standard) {
					t.Fatal("direct pack", c.name)
				}
				key := [2]string{rec["case"], names[j][mode]}
				if plans[key] != digest512(p.data) {
					t.Fatal("stream digest", key)
				}
				c.check(t, rec["case"], p)
				checked += 4 * c.m
				lengths[j][mode] += p.Bytes()
			}
		}
	})
	if used != len(records) || checked != 11596960 {
		t.Fatal(checked)
	}
	if lengths[0][0] != 2823714 || lengths[1][0] != 2694734 || lengths[1][3] != 2812249 {
		t.Fatal(lengths)
	}
	t.Log(checked, "components", lengths)
}
