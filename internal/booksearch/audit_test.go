package booksearch_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"fmatrix/internal/booksearch"
	"fmatrix/internal/indexpanel"
)

// Only the 26 development frames from the original dictionary experiment.
// The normal tests don't need the local generated frame directory.
func TestBookSearchAudit(t *testing.T) {
	if os.Getenv("FMATRIX_BOOK_AUDIT") != "1" {
		t.Skip("optional development book frames")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/book/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		v, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return v[1:]
	}
	number := func(s string) int {
		u, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return u
	}
	signed := func(buf []byte) []int8 {
		a := make([]int8, len(buf))
		for i, v := range buf {
			a[i] = int8(v)
		}
		return a
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != 26 || len(plans) != 26*20 {
		t.Fatal("development roster")
	}
	var w booksearch.Workspace
	var dist [8128]uint16
	var answers, programs int
	type work struct {
		Initial, NewAll, NewScreen, Rechecks, Steps, PeakHeap int
		WordAll, WordScreen                                   int
	}
	var byBand [3]work
	var total work
	var full, shortened, finished, steps2, new2, rechecks2, words2, peak2 int
	all := sha256.New()
	for i, meta := range cases {
		name, m := meta[0], number(meta[2])
		if !strings.HasPrefix(name, "book-") || strings.ContainsAny(name, "/\\") {
			t.Fatal("name")
		}
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if err != nil || hash(frame) != meta[13] {
			t.Fatal(name, "frame", err)
		}
		b0 := 64 + 128*m
		y0 := b0 + 512
		h0 := y0 + ((16*m + 31) &^ 31)
		a, b := signed(frame[64:b0]), signed(frame[b0:y0])
		answer, aux := frame[y0:y0+16*m], frame[h0:h0+number(meta[11])]
		p, err := w.SearchDistances(a, m, &dist)
		if err != nil || p.Nonzero != number(meta[10]) {
			t.Fatal(name, "plan", err)
		}
		cost := w.Stats()
		q, err := w.SearchAll(a, m, &dist)
		ref := w.Stats()
		if err != nil || !reflect.DeepEqual(p, q) || ref.Initial != 8128 || cost.Initial != ref.Initial ||
			cost.Rechecks != ref.Rechecks || cost.Steps != ref.Steps || cost.PeakHeap != ref.PeakHeap ||
			cost.Extensions > ref.Extensions {
			t.Fatal(name, "control", cost, ref, err)
		}
		band := 0
		if i >= 14 {
			band = 1 + (i-14)/6
		}
		for _, s := range []*work{&byBand[band], &total} {
			s.Initial += cost.Initial
			s.NewAll += ref.Extensions
			s.NewScreen += cost.Extensions
			s.Rechecks += cost.Rechecks
			s.Steps += cost.Steps
			s.PeakHeap = max(s.PeakHeap, cost.PeakHeap)
			base := cost.Initial + cost.Rechecks
			s.WordAll += (base + ref.Extensions) * ((m + 63) / 64)
			s.WordScreen += (base + cost.Extensions) * ((m + 63) / 64)
		}
		t.Logf("%s steps=%d peak=%d rechecks=%d new=%d -> %d", name, cost.Steps, cost.PeakHeap, cost.Rechecks, ref.Extensions, cost.Extensions)
		var dist2 [8128]uint16
		p2, err := w.Search2(a, m, &dist2)
		s2 := w.Stats()
		if err != nil || !reflect.DeepEqual(onlyTwo(p), p2) || dist != dist2 || s2.Steps > cost.Steps {
			t.Fatal(name, "2 KiB prefix", err)
		}
		if s2.Steps < cost.Steps {
			shortened++
		} else if s2.Steps > 0 {
			full++
		} else {
			finished++
		}
		steps2 += s2.Steps
		new2 += s2.Extensions
		rechecks2 += s2.Rechecks
		words2 += (s2.Initial + s2.Extensions + s2.Rechecks) * ((m + 63) / 64)
		peak2 = max(peak2, s2.PeakHeap)
		all.Write([]byte("trit-" + strings.TrimPrefix(name, "book-") + "\x00"))
		for j, q := range []booksearch.Plan{p.Plain2, p.Plain4, p.PDual2, p.PDual4} {
			r := plans[i*20+9+j]
			method := [...]string{"plain2", "plain4", "pdual2", "pdual4"}[j]
			d, offset := number(r[11]), number(r[12])
			if r[0] != name || r[1] != method || q.Dual != (j >= 2) || q.Slots != number(r[10]) ||
				q.Size != number(r[7]) || q.Terms != number(r[3]) || len(q.Program) != 4*d ||
				p.Zero != number(r[6]) || !bytes.Equal(q.Program, aux[offset:offset+4*d]) || hash(q.Program) != r[14] {
				t.Fatalf("%s %s got slots=%d size=%d terms=%d d=%d zero=%d sha=%s", name, method, q.Slots, q.Size, q.Terms, len(q.Program)/4, p.Zero, hash(q.Program))
			}
			wire := auditStream(t, a, q)
			if len(wire) != q.Size || hash(wire) != r[16] {
				t.Fatal(name, method, "body")
			}
			var hdr [8]byte
			binary.LittleEndian.PutUint32(hdr[:], uint32(d))
			binary.LittleEndian.PutUint32(hdr[4:], uint32(len(wire)))
			all.Write(hdr[:])
			all.Write(wire)
			obj, err := indexpanel.PackTritBook(a, m, 128, indexpanel.BookBasis, q.Dual, q.Slots, q.Size, q.Program, nil)
			if err != nil || obj.WorkLen4()*4 != number(r[8]) {
				t.Fatal(name, method, "pack", err)
			}
			dst := make([]int32, 4*m)
			if err = obj.Mul4(dst, b, make([]uint32, obj.WorkLen4())); err != nil {
				t.Fatal(err)
			}
			for l, x := range dst {
				if int32(binary.LittleEndian.Uint32(answer[4*l:])) != x {
					t.Fatal(name, method, "output", l)
				}
			}
			programs++
			answers += len(dst)
		}
	}
	got := fmt.Sprintf("%x", all.Sum(nil))
	if got != "03ed9f16c7d1a6051534adb2fcc8c5a33acff7d2ebd9c8d42a0cd1470f57e48f" || answers != 555808 || programs != 104 {
		t.Fatal(got, programs, answers)
	}
	t.Log("programs", programs, "answers", answers, "wire SHA-256", got)
	for i, s := range byBand {
		t.Logf("band=%d %+v", i, s)
	}
	t.Logf("all %+v", total)
	t.Logf("2KiB shortened=%d unchanged=%d empty=%d steps=%d new=%d rechecks=%d words=%d peak=%d",
		shortened, full, finished, steps2, new2, rechecks2, words2, peak2)
}

func onlyTwo(p booksearch.Plans) booksearch.Plans {
	p.Plain4 = booksearch.Plan{}
	p.PDual4 = booksearch.Plan{}
	return p
}

// Replay the serialized words separately from the planner and the packing
// API. Hash the entire result, including row order, sign order and headers.
func auditStream(t *testing.T, a []int8, p booksearch.Plan) []byte {
	stream := make([]byte, 0, p.Size)
	stream = append(stream, p.Program...)
	var tags []byte
	for i := 0; i < len(a); i += 128 {
		var v [512]int8
		copy(v[:], a[i:i+128])
		for k := 0; k < len(p.Program); k += 4 {
			word := binary.LittleEndian.Uint32(p.Program[k:])
			x, y, sub, z := word&511, word>>9&511, word>>19&1, word>>23
			if p.Dual {
				x, y, sub, z = x/2, y/2, y%2, z/2
			}
			sign := v[x]
			if sign*v[y] == 1-2*int8(sub) {
				v[x], v[y] = 0, 0
			} else {
				sign = 0
			}
			if v[z] != 0 {
				t.Fatal("live overwrite", i/128, k/4)
			}
			v[z] = sign
		}
		for part := 0; part < 2; part++ {
			n := 0
			for j, s := range v[:p.Slots] {
				if s == 0 || !p.Dual && s != 1-2*int8(part) {
					continue
				}
				slot := j
				if p.Dual {
					slot = 2*j + int((1-s)/2)
				}
				stream = binary.LittleEndian.AppendUint16(stream, uint16(8*slot))
				n++
			}
			tags = append(tags, byte(128-n))
			if p.Dual {
				break
			}
		}
	}
	for i := len(tags) - 1; i >= 0; i-- {
		stream = append(stream, tags[i])
	}
	return stream
}
