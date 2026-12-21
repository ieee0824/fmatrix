package main

import (
	"bytes"
	"hash/crc32"
	"testing"
	"time"
)

func fakeReplies(payloads ...[]byte) *fakePort {
	var buf []byte
	for _, data := range payloads {
		buf = append(buf, words(0x31584d46, 0, uint32(len(data)), crc32.ChecksumIEEE(data))...)
		buf = append(buf, data...)
	}
	return &fakePort{Reader: bytes.NewReader(buf)}
}

func TestLeftDescriptor(t *testing.T) {
	payload := words(54, 1, 2, 7, 1, 0, 8, 1, 18, 41, 4, 0, 77)
	for _, mode := range []uint32{14, 25, 51, 53, 54, 55, 56, 57, 58, 59, 60, 23, 37, 38, 45, 46, 47, 48, 49} {
		le.PutUint32(payload, mode)
		desc, err := leftOf(payload, 789)
		want := 36
		if mode >= 53 && mode <= 60 {
			want = 48
		}
		if err != nil || desc.id != 789 || desc.end != want || desc.crc != crc32.ChecksumIEEE(payload[24:want]) {
			t.Fatal(mode, desc, err)
		}
		for i := 0; i <= want; i++ {
			if _, err = leftOf(payload[:i], 0); err == nil {
				t.Fatal("short prefix", mode, i)
			}
		}
	}
	le.PutUint32(payload, 54)
	for _, tc := range []struct {
		index int
		value uint32
	}{{0, 13}, {0, 29}, {0, 52}, {4, 2}, {5, 1}, {6, 0}, {6, ^uint32(0)}, {7, ^uint32(0)}} {
		bad := bytes.Clone(payload)
		le.PutUint32(bad[4*tc.index:], tc.value)
		if _, err := leftOf(bad, 0); err == nil {
			t.Fatal(tc)
		}
	}
}

func TestRetainAcknowledgementAndFallback(t *testing.T) {
	oldProgress, oldLimit := *progress, readLimit
	*progress = false
	defer func() { *progress = oldProgress; readLimit = oldLimit }()
	req := words(54, 1, 2, 1, 1, 0, 8, 1, 18, 41, 4, 0, 77)
	id := crc32.ChecksumIEEE(req)
	prev, err := leftOf(req, 1234)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		ack           []byte
		start, reused int
		fail          bool
	}{
		{"ok", words(keepLeft, id, prev.id, 48), 48, 24, false},
		{"stale", words(keepLeft, id, prev.id, 0), 0, 0, false},
		{"wrong offset", words(keepLeft, id, prev.id, 47), 0, 0, true},
		{"wrong op", words(18, id, prev.id, 48), 0, 0, true},
		{"wrong next", words(keepLeft, id^1, prev.id, 48), 0, 0, true},
		{"wrong prev", words(keepLeft, id, prev.id^1, 48), 0, 0, true},
		{"short", words(keepLeft, id, prev.id), 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := prev
			f := fakeReplies(tc.ack, words(id, uint32(len(req))), words(2, 1, 99, 28, 4, id), words(id, 0, 99))
			var timing transferTimes
			r, e := timing.streamProduct(f, req, 1, time.Second, &old)
			if (e != nil) != tc.fail {
				t.Fatal(e)
			}
			if tc.fail {
				if old != prev || f.request.Len() != 56 {
					t.Fatal("ack modified state or another packet sent")
				}
				return
			}
			if old.id != id || word(r, 4) != 99 || timing.Reused != tc.reused {
				t.Fatal(old, r, timing)
			}
			data := f.request.Bytes()
			want := words(keepLeft, id, prev.id, uint32(len(req)), 48, 54, 1, 2, 1, crc32.ChecksumIEEE(req[24:48]))
			if !bytes.Equal(data[16:56], want) {
				t.Fatal("reuse declaration")
			}
			upload := data[56+16:]
			if word(upload, 0) != 18 || word(upload, 3) != uint32(tc.start) ||
				!bytes.Equal(upload[16:16+len(req)-tc.start], req[tc.start:]) {
				t.Fatal("upload did not resume at accepted offset")
			}
		})
	}
	for _, pos := range []int{4, 8, 32, 40} {
		changed := bytes.Clone(req)
		changed[pos] ^= 2
		next, e := leftOf(changed, 456)
		if e != nil {
			t.Fatal(e)
		}
		if start, e := prev.resume(nil, changed, next); start != 0 || e != nil {
			t.Fatal("reused modified A", pos)
		}
	}
}

func TestPanel4RetainedSize(t *testing.T) {
	for _, shape := range [][3]int{{1, 1, 1}, {3, 7, 5}, {33, 65, 31}, {16, 127, 3}, {512, 512, 32}} {
		m, k, n := shape[0], shape[1], shape[2]
		x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
		for _, name := range []string{"panel4", "panel4-24"} {
			buf, left, ok := x.encode(name, 1)
			desc, err := leftOf(buf, 0)
			header := 24
			if name == "panel4-24" {
				header += 4
			}
			if !ok || err != nil || desc.end != header+left || desc.crc != crc32.ChecksumIEEE(buf[24:desc.end]) {
				t.Fatal(shape, name, desc, left, err)
			}
			if name != "panel4" {
				continue
			}
			for _, bad := range [][]byte{buf[:len(buf)-1], append(bytes.Clone(buf), 0)} {
				if _, err := leftOf(bad, 1); err == nil {
					t.Fatal("wrong length")
				}
			}
			for i := 1; i <= 3; i++ {
				bad := bytes.Clone(buf)
				le.PutUint32(bad[4*i:], 0xffffffff)
				if _, err := leftOf(bad, 1); err == nil {
					t.Fatal("bad shape")
				}
			}
		}
	}
}
