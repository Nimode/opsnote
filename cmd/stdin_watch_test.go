package cmd

import (
	"io"
	"testing"
	"time"
)

func TestWatchStdinTriggersOnEOF(t *testing.T) {
	pr, pw := io.Pipe()
	done := make(chan struct{}, 1)
	WatchStdin(pr, func() {
		done <- struct{}{}
	})

	if _, err := pw.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		t.Fatal("triggered before stdin closed")
	case <-time.After(50 * time.Millisecond):
	}

	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not trigger on stdin EOF")
	}
}
