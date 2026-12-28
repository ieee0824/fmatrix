//go:build arm.6 && !purego

package tritone

import "testing"

func TestARM(t *testing.T) {
	if !CheckARM() {
		t.Fatal("assembly tables or answers")
	}
}
