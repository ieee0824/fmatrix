//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe)

package indexpanel

// At most sixteen 256-entry tables and 512 entries of temporary
// storage. Each line holds four eight-byte terms.
type shadeWeights [16*64 + 128]uint32

type shadeBlock struct {
	first, size int // physical first movable line and count
	id          int // lowest movable byte ID, including the local offset
}

// pos+id is the absolute address in entries. Only complete lines of
// original terms may move. Edge fragments and appended recipes stay.
func shadeRange(pos, off, q int) shadeBlock {
	start := (pos + off + 3) / 4
	end := (pos + off + q) / 4
	return shadeBlock{start, max(0, end-start), 4*start - pos}
}

// Return the h-th largest frequency among the other lines in the set.
// Missing ways have weight zero. A single table cannot hit the same
// set twice with two movable lines: it spans at most 64 whole lines.
func (w *shadeWeights) other(line, h int) uint32 {
	var top [4]uint32
	for k := line % 128; k < len(w); k += 128 {
		if k == line {
			continue
		}
		f := w[k]
		for j := 0; j < h; j++ {
			if f > top[j] {
				f, top[j] = top[j], f
			}
		}
	}
	return top[h-1]
}

// Stable increasing order of the first n keys.
func shadeSort(order *[64]byte, key *[64]uint32, n int) {
	for i := range n {
		j := i
		for j > 0 && key[order[j-1]] > key[i] {
			order[j] = order[j-1]
			j--
		}
		order[j] = byte(i)
	}
}

// Minimize the references outside the top h per set, holding all
// other tables fixed. Adding weight f to a set costs min(f,other).
// Pair descending f with ascending other. Preserve ties in the cost
// by keeping the old placement whenever its cost is also optimal.
func (w *shadeWeights) assign(dst *[64]byte, b shadeBlock, h int) uint32 {
	var freq, key, price [64]uint32
	var src, slots [64]byte
	var before, after uint32
	for i := range b.size {
		line := b.first + i
		freq[i] = w[line]
		key[i] = ^freq[i]
		price[i] = w.other(line, h)
		before += min(freq[i], price[i])
		dst[i] = byte(i)
	}
	if before == 0 {
		return 0
	}
	shadeSort(&src, &key, b.size)
	shadeSort(&slots, &price, b.size)
	for j := range b.size {
		after += min(freq[src[j]], price[slots[j]])
	}
	if before == after {
		return 0
	}
	for j := range b.size {
		dst[src[j]] = slots[j]
		w[b.first+int(slots[j])] = freq[src[j]]
	}
	return before - after
}

// Compose the old-to-new term mapping with a permutation of complete
// lines. The within-line order and every fixed ID are unchanged.
func (b shadeBlock) compose(labels *[256]byte, slots *[64]byte) {
	for i, key := range labels {
		x := int(key) - b.id
		if uint(x) < uint(4*b.size) {
			labels[i] = byte(b.id + 4*int(slots[x/4]) + x%4)
		}
	}
}
