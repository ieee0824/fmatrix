//go:build !purego

package lowbit

//go:noescape
func decodeWords(dst *int8, table *ansTable, state *ansState, words *uint16, groups int) int

func (d *ansCursor) decode(out []int8, t *ansTable) {
	if len(out) == 0 {
		return
	}
	n := decodeWords(&out[0], t, &d.state, &d.words[0], len(out)/ansLanes)
	d.words = d.words[n:]
}
