//go:build arm.6 && !purego

package tritfew

import "testing"

func TestARM(t *testing.T) {
	if !CheckARM() {
		t.Fatal("ARM short, partial or dense row")
	}
}
