package main

import (
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"time"
)

var stream = flag.Bool("stream", false, "use a segmented upload and download for mul (automatic for large products)")

type transferTimes struct {
	// With a resident slot, the command response includes the entire result.
	Upload       time.Duration `json:"upload_ns"`
	Command      time.Duration `json:"command_ns"`
	Returned     int           `json:"returned_bytes"`
	PackedChunks int           `json:"packed_chunks"`
	Reused       int           `json:"reused_bytes,omitempty"`
	Download     time.Duration `json:"download_ns,omitempty"`
}

// The monitor checks each frame. The id guards against stale responses, while
// the rolling output sum verifies the order after reassembling the fragments.
func (times *transferTimes) bulkProduct(p io.ReadWriter, req []byte, count int, limit time.Duration) ([]byte, error) {
	return times.streamProduct(p, req, count, limit, nil)
}

func (times *transferTimes) streamProduct(p io.ReadWriter, req []byte, count int, limit time.Duration, prior *retainedLeft) ([]byte, error) {
	if len(req) < 24 || len(req) > 129<<20 || count <= 0 || count > 1<<24 {
		return nil, fmt.Errorf("exceeds streamed memory limits")
	}
	started := time.Now()
	id := crc32.ChecksumIEEE(req)
	previous := readLimit
	defer func() { readLimit = previous }()
	readLimit = 4 * time.Second
	var next retainedLeft
	offset := 0
	times.Reused = 0
	if prior != nil {
		var err error
		next, err = leftOf(req, id)
		if err != nil {
			return nil, err
		}
		offset, err = prior.resume(p, req, next)
		if err != nil {
			return nil, err
		}
		times.Reused = max(0, offset-24)
	}
	send := stage("upload bytes", len(req)-offset)
	for start := offset; start < len(req); {
		end := min(start+4064, len(req))
		input := append(words(18, id, uint32(len(req)), uint32(start)), req[start:end]...)
		ack, err := retryProduct(p, input)
		if err != nil {
			return nil, fmt.Errorf("stream upload offset %d: %w", start, err)
		}
		if len(ack) != 8 || word(ack, 0) != id || word(ack, 1) != uint32(end) {
			return nil, fmt.Errorf("stream upload acknowledgement at %d", start)
		}
		start = end
		send.advance(end - offset)
	}
	uploaded := time.Now()
	times.Upload = uploaded.Sub(started)
	readLimit = limit
	phase("Pi computing, waiting for the result without polling USB")
	meta, err := retryProduct(p, words(19, id))
	if err != nil {
		return nil, fmt.Errorf("stream computation: %w", err)
	}
	if len(meta) != 24 || word(meta, 1) != 1 || word(meta, 4) != uint32(count*4) || word(meta, 5) != id {
		return nil, fmt.Errorf("unexpected stream result header")
	}
	computed := time.Now()
	times.Command = computed.Sub(uploaded)
	readLimit = 4 * time.Second
	reply := make([]byte, 16+4*count)
	copy(reply, meta[:16])
	chunk := 16384
	if word(meta, 3) >= 14 {
		chunk = 512 << 10
	}
	op := uint32(20)
	if *packOutput && word(meta, 3) >= 20 {
		op = 28
	}
	panels := panelResult(word(req, 0))
	var sum uint32
	var scratch []byte
	if panels {
		if word(meta, 3) < 30 {
			return nil, fmt.Errorf("panel output requires app v30 or later")
		}
		scratch = make([]byte, min(chunk, count*4))
	}
	receive := stage("decoded output bytes", count*4)
	for start := 0; start < count*4; {
		end := min(start+chunk, count*4)
		part, err := retryProduct(p, words(op, id, uint32(start), uint32(end-start)))
		if err != nil {
			return nil, fmt.Errorf("stream download offset %d: %w", start, err)
		}
		dst := reply[16+start : 16+end]
		if panels {
			dst = scratch[:end-start]
		}
		if op == 28 {
			if err := decodeResult(dst, part, id, start); err != nil {
				return nil, err
			}
			times.Returned += len(part) - 16
			if word(part, 3) == 1 {
				times.PackedChunks++
			}
		} else {
			if len(part) != 8+end-start || word(part, 0) != id || word(part, 1) != uint32(start) {
				return nil, fmt.Errorf("unexpected download fragment at %d", start)
			}
			copy(dst, part[8:])
			times.Returned += len(part) - 8
		}
		if panels {
			sum, err = putPanels(reply[16:], int(word(req, 1)), int(word(req, 3)), start, dst, sum)
			if err != nil {
				return nil, err
			}
		}
		start = end
		receive.advance(end)
	}
	if !panels {
		for i := 0; i < count; i++ {
			sum = sum*31 + word(reply, 4+i)
		}
	}
	if sum != word(reply, 2) {
		return nil, fmt.Errorf("reassembled product checksum mismatch")
	}
	times.Download = time.Since(computed)
	if prior != nil {
		if word(meta, 3) < 28 {
			return nil, fmt.Errorf("reusing A requires app v28 or later")
		}
		*prior = next
	}
	return reply, nil
}
