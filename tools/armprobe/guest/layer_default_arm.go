//go:build arm && armprobe && !columns && factorprobe && !layerprobe && !mergeprobe

package main

const layerModes = 0

// Calls to this function are eliminated when building the factor guest.
func compileLayer(id int, a []int64, m, n, w int) (factorProgram, error) {
	return nil, nil
}
