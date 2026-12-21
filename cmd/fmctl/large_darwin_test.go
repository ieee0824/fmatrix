package main

import "testing"

func TestLargePMUResponse(t *testing.T) {
	b := words(987, 62, 0x11111111, 24, 512, 123, 4096, 6,
		17, 64, 51, 77, 0x200, 0x410fb767, 0x1d152152, 1, 4, 2, 1025)
	got, err := decodeLargeCounters(b, 4096)
	if err != nil || got != ",4294967313,64,17179869235,8589934669,512,410fb767,1d152152,1025" {
		t.Fatal(got, err)
	}
	if _, err := decodeLargeCounters(b[:60], 4096); err == nil {
		t.Fatal("missing high words")
	}
	if _, err := decodeLargeCounters(b, 512); err == nil {
		t.Fatal("wrong divider")
	}
	for index, bad := range map[int]uint32{3: 23, 9: 1, 12: 0x10, 13: 0x410fc080, 18: 0} {
		old := word(b, index)
		le.PutUint32(b[index*4:], bad)
		if _, err := decodeLargeCounters(b, 4096); err == nil {
			t.Fatal("accepted metadata", index, bad)
		}
		le.PutUint32(b[index*4:], old)
	}
}
