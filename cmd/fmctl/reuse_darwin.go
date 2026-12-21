package main

import (
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"time"
)

var reuseLeft = flag.Bool("tile-reuse", false, "retain A between column tiles within a row band (v28+, panel4 needs v29)")

const keepLeft = 0x31554146

// Only modes with a request prefix independent of the number of columns
// can use this protocol. New row bands always begin with a full request.
func leftFirst(mode uint32) bool {
	return mode == 50 || mode == 51 || mode == 14 || mode == 25 || mode >= 53 && mode <= 60 || mode == 23 ||
		mode == 37 || mode == 38 || mode >= 45 && mode <= 49
}

type retainedLeft struct {
	id, mode, m, k, crc uint32
	end                 int
}

func leftOf(req []byte, id uint32) (retainedLeft, error) {
	if len(req) <= 28 || len(req) > 129<<20 || !leftFirst(word(req, 0)) ||
		word(req, 4) != 1 || word(req, 5) != 0 {
		return retainedLeft{}, fmt.Errorf("not a reusable left operand")
	}
	mode := word(req, 0)
	end := uint64(28) + uint64(word(req, 6))
	if mode >= 53 && mode <= 60 {
		if len(req) <= 32 {
			return retainedLeft{}, fmt.Errorf("truncated patch lengths")
		}
		end += 4 + 8*uint64(word(req, 7))
	}
	if mode == 50 {
		m, k, n := int(word(req, 1)), int(word(req, 2)), int(word(req, 3))
		if min(m, k, n) < 1 || max(m, k, n) > 8192 {
			return retainedLeft{}, fmt.Errorf("invalid panel4 dimensions")
		}
		total, _ := panelSizes(m, k, n)
		if total != len(req) {
			return retainedLeft{}, fmt.Errorf("invalid padded panel4 size")
		}
		end = uint64(requestHeader + 4*roundFour(m)*((k+1)&^1))
	}
	if mode != 50 && word(req, 6) == 0 || end >= uint64(len(req)) {
		return retainedLeft{}, fmt.Errorf("invalid left length")
	}
	return retainedLeft{id, mode, word(req, 1), word(req, 2), crc32.ChecksumIEEE(req[24:end]), int(end)}, nil
}

// The host always rechecks the current encoding. A zero offset from the
// device means that its copy was unavailable. Upload the entire request
// from position zero in that case. Never treat a bad ack as permission to
// skip data. The same function estimates the ideal payload for offline plans.
func (prev retainedLeft) resume(p io.ReadWriter, req []byte, next retainedLeft) (int, error) {
	if prev.end == 0 || prev.mode != next.mode || prev.m != next.m || prev.k != next.k ||
		prev.end != next.end || prev.crc != next.crc {
		return 0, nil
	}
	if p == nil {
		return next.end, nil
	}
	cmd := words(keepLeft, next.id, prev.id, uint32(len(req)), uint32(next.end),
		next.mode, next.m, next.k, word(req, 3), next.crc)
	old := readLimit
	defer func() { readLimit = old }()
	readLimit = 4*time.Second + time.Duration(next.end)*100*time.Nanosecond
	ack, err := retryProduct(p, cmd)
	if err != nil {
		return 0, fmt.Errorf("retaining left matrix: %w", err)
	}
	if len(ack) != 16 || word(ack, 0) != keepLeft || word(ack, 1) != next.id ||
		word(ack, 2) != prev.id || word(ack, 3) != 0 && int(word(ack, 3)) != next.end {
		return 0, fmt.Errorf("unexpected reuse acknowledgement")
	}
	start := int(word(ack, 3))
	if start == 0 {
		phase("left matrix unavailable, uploading full tile")
	} else {
		phase("reusing %d encoded left bytes", start-24)
	}
	return start, nil
}
