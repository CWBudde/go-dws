package testutil

import (
	"bytes"
	"os"
	"testing"
)

func TestBoundedProbe(t *testing.T) {
	RunBoundedProbe(t, "TestProbePayload", []byte{0, '\n', 0xff})
}

func TestProbePayload(t *testing.T) {
	ReplayBoundedProbe(t, []byte{1}, func(t *testing.T, data []byte) {
		want := []byte{1}
		if t.Name() == os.Getenv(probeEnv) {
			want = []byte{0, '\n', 0xff}
		}
		if !bytes.Equal(data, want) {
			t.Fatalf("got %x, want %x", data, want)
		}
	})
}
