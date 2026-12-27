//go:build !purego && !armprobe

package indexpanel

//go:noescape
func streamLoadARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func streamSignedARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func streamMaskARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func streamAtomsARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func streamPatchLoadARM64(dst *int32, b *int8, data *byte, n int)

//go:noescape
func streamPatchSignedARM64(dst *int32, b *int8, data *byte, n int)

//go:noescape
func streamPatchWordsARM64(dst *int32, b *int8, data *byte, n int)

//go:noescape
func streamPatchRowsARM64(dst *int32, b *int8, data *byte, n int)

//go:noescape
func streamPatchWideARM64(dst *int32, b *int8, data *byte, n int)

func streamNativePlain(w []uint32, b []int8, d []byte, base uint64, load bool) int {
	if load {
		return streamLoadARM64(&w[0], &b[0], &d[0], base, len(w)/2)
	}
	return streamSignedARM64(&w[0], &b[0], &d[0], base, len(w)/2)
}

func streamNativeBlocks(w []uint32, b []int8, d []byte, base uint64, atoms bool) int {
	if atoms {
		return streamAtomsARM64(&w[0], &b[0], &d[0], base, len(w)/8)
	}
	return streamMaskARM64(&w[0], &b[0], &d[0], base, len(w)/8)
}

func streamNativePatch(dst []int32, b []int8, d []byte, load bool, fix StreamPatches) bool {
	switch fix {
	case StreamWords:
		streamPatchWordsARM64(&dst[0], &b[0], &d[0], len(d)/2)
	case StreamRows:
		if len(b) > 256 {
			streamPatchWideARM64(&dst[0], &b[0], &d[0], len(d))
			return true
		}
		streamPatchRowsARM64(&dst[0], &b[0], &d[0], len(d))
	default:
		if load {
			streamPatchLoadARM64(&dst[0], &b[0], &d[0], len(d)/3)
		} else {
			streamPatchSignedARM64(&dst[0], &b[0], &d[0], len(d)/3)
		}
	}
	return true
}
