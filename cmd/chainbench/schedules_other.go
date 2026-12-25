//go:build !chainbench || !arm64 || purego

package main

func contestMethods(*problem, []int32, string) []trial {
	panic("contest requires arm64 with -tags chainbench")
}

func octetMethods(*problem, []int32, string) []trial {
	panic("octets requires arm64 with -tags chainbench")
}

func schedules(*problem, []int32, bool) []trial { panic("core requires arm64 with -tags chainbench") }

func confirmation(*problem, []int32) []trial { panic("confirm requires arm64 with -tags chainbench") }

func zipMethods(*problem, []int32, string) []trial { panic("zip requires arm64 with -tags chainbench") }
