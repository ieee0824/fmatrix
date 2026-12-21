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
		v, err := bulkProduct(f, input, count, time.Second)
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
	reply, err := bulkProduct(port, req, count, time.Second)
	if err != nil || len(reply) != 16+4*count || port.Len() != 0 {
		t.Fatal(len(reply), err)
	}
}
