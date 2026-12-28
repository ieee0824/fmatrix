//go:build arm.6 && armprobe && columns && indexprobe && !purego && emitprobe

package main

// The guest validates n against its input limit before slicing the envelope.
func indexAuxBytes(_ int, n uint32) int { return int(n) }
