package main

import (
	"bytes"
	"hash/crc32"
	"testing"
	"time"
)

type fakePort struct {
	*bytes.Reader
	request bytes.Buffer
}

func (f *fakePort) Write(b []byte) (int, error) { return f.request.Write(b) }

func TestApplicationVersionBeforeAutomaticPacking(t *testing.T) {
	prior, timeout := *planVersion, readLimit
	defer func() { *planVersion, readLimit = prior, timeout }()
	*planVersion = 25
	if v, err := appVersion(nil, "memory"); err != nil || v != 25 {
		t.Fatal(v, err)
	}
	makePort := func(version, answer uint32) *fakePort {
		payload := words(0, 1, answer, version, answer)
		frame := append(words(0x31584d46, 0, uint32(len(payload)), crc32.ChecksumIEEE(payload)), payload...)
		return &fakePort{Reader: bytes.NewReader(frame)}
	}
	for _, name := range []string{"auto", "memory", "patch16-combined", "vector4-w32-24"} {
		port := makePort(27, 0x3f800000)
		if v, err := appVersion(port, name); err != nil || v != 27 || port.request.Len() != 48 {
			t.Fatal(v, name, err)
		}
	}
	for _, port := range []*fakePort{makePort(25, 0x3f800000), makePort(27, 0), makePort(0, 0x3f800000)} {
		if _, err := appVersion(port, "patch16-combined"); err == nil {
			t.Fatal("accepted unsuitable target")
		}
	}
	for _, name := range []string{"patch8", "patch8-combined", "patch8-scalar", "patch8-vector", "patch16-vector", "patch16-pipe"} {
		for _, version := range []uint32{27, 28, 29, 30} {
			*planVersion = uint(version)
			online, err := appVersion(makePort(version, 0x3f800000), name)
			offline, planErr := appVersion(nil, name)
			if (err == nil) != (version >= 29) || (planErr == nil) != (err == nil) || online != offline || err == nil && online != version {
				t.Fatal(name, version, online, offline, err, planErr)
			}
		}
	}
	old := makePort(14, 0x3f800000)
	if v, err := appVersion(old, "stripe"); err != nil || v != 0 || old.request.Len() != 0 {
		t.Fatal(v, err)
	}
}
func TestFrame(t *testing.T) {
	payload := []byte{1, 4, 3, 7}
	for i := 0; i < 4; i++ {
		r := append(words(0x31584d46, 0, 4, crc32.ChecksumIEEE(payload)), payload...)
		if i > 0 {
			r[(i-1)*8] ^= 1
		}
		f := &fakePort{Reader: bytes.NewReader(r)}
		out, e := call(f, 2, payload)
		if i == 0 {
			if e != nil || !bytes.Equal(out, payload) || word(f.request.Bytes(), 1) != 2 {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal("accepted corrupted frame")
		}
	}
}

func TestBulkFraming(t *testing.T) {
	input := make([]byte, 9061)
	for i := range input {
		input[i] = byte(i * 41)
	}
	id := crc32.ChecksumIEEE(input)
	const count = 8193
	result := make([]byte, 4*count)
	var sum uint32
	for i := 0; i < count; i++ {
		u := uint32(i * 7777)
		le.PutUint32(result[4*i:], u)
		sum = 31*sum + u
	}
	for _, bad := range []string{"", "upload", "metadata", "offset", "checksum", "short"} {
		var packets []byte
		respond := func(x []byte) {
			packets = append(packets, words(0x31584d46, 0, uint32(len(x)), crc32.ChecksumIEEE(x))...)
			packets = append(packets, x...)
		}
		for _, end := range []uint32{4064, 8128, uint32(len(input))} {
			if bad == "upload" {
				end++
			}
			respond(words(id, end))
		}
		h := words(37, 1, sum, 10, 4*count, id)
		if bad == "metadata" {
			h[16] ^= 1
		}
		if bad == "checksum" {
			h[8] ^= 1
		}
		respond(h)
		for pos := 0; pos < len(result); pos += 16384 {
			q := append(words(id, uint32(pos)), result[pos:min(len(result), pos+16384)]...)
			if bad == "offset" {
				q[4] ^= 1
			}
			if bad == "short" {
				q = q[:len(q)-1]
			}
			respond(q)
		}
		f := &fakePort{Reader: bytes.NewReader(packets)}
		v, err := new(transferTimes).bulkProduct(f, input, count, time.Second)
		if bad == "" {
			if err != nil || len(v) != len(result)+16 || !bytes.Equal(v[16:], result) {
				t.Fatal(err)
			}
			frames := f.request.Bytes()
			var reassembled []byte
			for j, want := range []uint32{18, 18, 18, 19, 20, 20, 20} {
				n := int(word(frames, 2))
				data := frames[16 : 16+n]
				if word(frames, 1) != 2 || word(data, 0) != want || word(data, 1) != id || crc32.ChecksumIEEE(data) != word(frames, 3) {
					t.Fatalf("request %d", j)
				}
				if want == 18 {
					if int(word(data, 3)) != len(reassembled) {
						t.Fatal(j)
					}
					reassembled = append(reassembled, data[16:]...)
				}
				frames = frames[16+n:]
			}
			if len(frames) != 0 || !bytes.Equal(input, reassembled) {
				t.Fatal("wrong upload")
			}
		} else if err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestLargeReplyChunks(t *testing.T) {
	req := words(10, 1, 1, 1, 1, 0)
	id := crc32.ChecksumIEEE(req)
	const count = (512<<10)/4 + 3
	var packets []byte
	respond := func(x []byte) {
		packets = append(packets, words(0x31584d46, 0, uint32(len(x)), crc32.ChecksumIEEE(x))...)
		packets = append(packets, x...)
	}
	respond(words(id, uint32(len(req))))
	respond(words(25, 1, 0, 14, count*4, id))
	respond(append(words(id, 0), make([]byte, 512<<10)...))
	respond(append(words(id, 512<<10), make([]byte, 12)...))
	port := &fakePort{Reader: bytes.NewReader(packets)}
	reply, err := new(transferTimes).bulkProduct(port, req, count, time.Second)
	if err != nil || len(reply) != 16+4*count || port.Len() != 0 {
		t.Fatal(len(reply), err)
	}
}

func TestUpdateTransition(t *testing.T) {
	data := []byte("test application")
	checksum := crc32.ChecksumIEEE(data)
	frame := func(b []byte) []byte {
		return append(words(0x31584d46, 0, uint32(len(b)), crc32.ChecksumIEEE(b)), b...)
	}
	for _, tc := range []struct {
		op         uint32
		start, end int32
		generation uint32
	}{
		{3, -1, 0, 1}, {3, 0, 1, 4}, {3, 1, 0, 5}, {4, 0, 0, 3}, {4, -1, -1, 0},
	} {
		before := deviceState{sd: 1, slot: tc.start, generation: tc.generation}
		if tc.op == 3 {
			before.generation--
		}
		for _, bad := range []string{"", "slot", "generation", "size", "crc", "ack", "lost", "sd"} {
			ack := words(tc.generation, checksum)
			st := words(0x314d5a46, 1, uint32(tc.end), tc.generation, uint32(len(data)), checksum, 0, 1)
			switch bad {
			case "slot":
				st[8] ^= 1
			case "generation":
				st[12] ^= 1
			case "size":
				st[16] ^= 1
			case "crc":
				st[20] ^= 1
			case "ack":
				ack[0] ^= 1
			case "sd":
				st[4] ^= 1
			}
			frames := append(frame(ack), frame(st)...)
			if bad == "lost" {
				frames = nil
			}
			f := &fakePort{Reader: bytes.NewReader(frames)}
			err := sendUpdate(f, tc.op, before, make([]byte, 16), data)
			if (err == nil) != (bad == "") {
				t.Fatalf("%+v %s: %v", tc, bad, err)
			}
			// An ambiguous acknowledgement never causes a second update.
			req := f.request.Bytes()
			sz := 16 + 16 + len(data)
			if len(req) < sz || word(req, 1) != tc.op || !(len(req) == sz || len(req) == sz+16 && word(req[sz:], 1) == 1) {
				t.Fatalf("unexpected requests %x", req)
			}
		}
	}
	for _, s := range []deviceState{{sd: 0}, {sd: 1, generation: ^uint32(0)}} {
		f := &fakePort{Reader: bytes.NewReader(nil)}
		if sendUpdate(f, 3, s, nil, data) == nil || f.request.Len() != 0 {
			t.Fatal("unexpected SD write")
		}
	}
}
