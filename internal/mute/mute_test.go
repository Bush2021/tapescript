package mute

import (
	"os"
	"testing"
	"time"
)

// TestMute mutes the computer's sound for a moment, when MUTE_TEST is
// set.
func TestMute(t *testing.T) {
	if os.Getenv("MUTE_TEST") == "" {
		t.Skip("MUTE_TEST is not set")
	}
	restore, err := Mute()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	restore()
}
