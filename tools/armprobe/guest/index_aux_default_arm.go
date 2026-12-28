//go:build arm.6 && armprobe && columns && indexprobe && !purego && !emitprobe

package main

// Existing fixtures reserve one row-index word per output.
func indexAuxBytes(m int, _ uint32) int { return 4 * m }
