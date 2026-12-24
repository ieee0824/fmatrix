package worddot

// Four eight-position tables cover 32 input terms. Keep the mode
// selection and the slice bounds tests out of each plane lookup.
func lookup8(row []byte, table []uint32, w int) uint32 {
	var sum uint32
	switch w {
	case 1:
		for len(row) >= 4 {
			t := table[:1024]
			sum -= t[row[0]] + t[256+int(row[1])] + t[512+int(row[2])] + t[768+int(row[3])]
			row, table = row[4:], table[1024:]
		}
	case 2:
		for len(row) >= 8 {
			t := table[:1024]
			pos := t[row[0]] + t[256+int(row[2])] + t[512+int(row[4])] + t[768+int(row[6])]
			neg := t[row[1]] + t[256+int(row[3])] + t[512+int(row[5])] + t[768+int(row[7])]
			sum += pos - neg<<1
			row, table = row[8:], table[1024:]
		}
	case 4:
		for len(row) >= 16 {
			t := table[:1024]
			sum += t[row[0]] + t[row[1]]<<1 + t[row[2]]<<2 - t[row[3]]<<3
			sum += t[256+int(row[4])] + t[256+int(row[5])]<<1 + t[256+int(row[6])]<<2 - t[256+int(row[7])]<<3
			sum += t[512+int(row[8])] + t[512+int(row[9])]<<1 + t[512+int(row[10])]<<2 - t[512+int(row[11])]<<3
			sum += t[768+int(row[12])] + t[768+int(row[13])]<<1 + t[768+int(row[14])]<<2 - t[768+int(row[15])]<<3
			row, table = row[16:], table[1024:]
		}
	}
	for len(row) > 0 {
		t := table[:256]
		switch w {
		case 4:
			sum += t[row[0]] + t[row[1]]<<1 + t[row[2]]<<2 - t[row[3]]<<3
		case 2:
			sum += t[row[0]] - t[row[1]]<<1
		case 1:
			sum -= t[row[0]]
		}
		table = table[256:]
		row = row[w:]
	}
	return sum
}
