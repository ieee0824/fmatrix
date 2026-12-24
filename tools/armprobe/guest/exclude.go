//go:build arm && armprobe && !columns

package main

func pause()
func resume()
func calibrateExclusion()

func calibratedExclusion() bool {
	calibrateExclusion()
	return region[uint32](workAddr+5*4096, 1)[0] == 0x23b4
}
