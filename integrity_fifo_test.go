//go:build !windows

package polipage_test

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestDocuments_VerifyFile_fifoIsIOErrorWithoutRequestOrHang(t *testing.T) {
	t.Parallel()
	server, calls, _ := verifyServer(t)
	client := newTestClient(t, server)
	path := filepath.Join(t.TempDir(), "pipe.pdf")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("cannot create a FIFO here: %v", err)
	}

	// Judged by its attributes: opening a FIFO without a writer blocks, so a
	// short timeout turns a regression into a failure instead of a hang.
	done := make(chan error, 1)
	go func() {
		_, err := client.Documents.VerifyFile(context.Background(), path)
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("VerifyFile did not return within 5 s: it opened the FIFO")
	}
	pErr := wantReadIOError(t, err, path)
	if want := "Failed to read file: " + path + ": not a regular file"; pErr.Message != want {
		t.Errorf("Message = %q, want %q", pErr.Message, want)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}
