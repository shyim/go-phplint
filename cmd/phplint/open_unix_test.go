//go:build unix

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRunRejectsNamedPipeWithoutBlocking(t *testing.T) {
	t.Parallel()

	fifo := filepath.Join(t.TempDir(), "pipe.php")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"--php-version", "8.5", fifo}, &stdout, &stderr)
	if exitCode != 2 {
		t.Fatalf("run() = %d, want 2", exitCode)
	}
	if !strings.Contains(stderr.String(), "not a regular file") {
		t.Fatalf("run() stderr = %q, want not a regular file", stderr.String())
	}
}
