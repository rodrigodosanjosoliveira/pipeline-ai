//go:build unix

package queue

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestQueueFIFORefusalWithoutHang(t *testing.T) {
	tests := []struct {
		name           string
		fifoFile       string
		seedQueue      bool
		checkQueueSame bool
	}{
		{
			name:           "SEC-02 FIFO at queue.json.lock refuses all operations immediately without hanging",
			fifoFile:       "queue.json.lock",
			seedQueue:      true,
			checkQueueSame: true,
		},
		{
			name:           "SEC-02 FIFO at queue.json refuses all operations immediately without hanging",
			fifoFile:       "queue.json",
			seedQueue:      false,
			checkQueueSame: false,
		},
	}

	opNames := []string{"Add", "Next(claim=false)", "Next(claim=true)", "MarkDone", "MarkFailed", "List"}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for idx, opName := range opNames {
				t.Run(opName, func(t *testing.T) {
					root := t.TempDir()
					stateDir := filepath.Join(root, ".pipeline-state")
					if err := os.MkdirAll(stateDir, 0o750); err != nil {
						t.Fatalf("mkdir stateDir: %v", err)
					}

					queuePath := filepath.Join(stateDir, "queue.json")
					if tt.seedQueue {
						if err := os.WriteFile(queuePath, []byte(validSeedQueueJSON), 0o600); err != nil {
							t.Fatalf("write seed queue.json: %v", err)
						}
					}

					fifoPath := filepath.Join(stateDir, tt.fifoFile)
					if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
						t.Fatalf("syscall.Mkfifo(%s): %v", fifoPath, err)
					}

					ops := allQueueOps(root, "T-1")
					done := make(chan error, 1)
					go func() {
						done <- ops[idx].run()
					}()

					select {
					case err := <-done:
						if err == nil {
							t.Fatalf("%s succeeded despite FIFO at %s; want fail-closed error", opName, fifoPath)
						}
					case <-time.After(2 * time.Second):
						t.Fatalf("SEC-02 %s hung attempting to open FIFO %s", opName, fifoPath)
					}

					if tt.checkQueueSame {
						got, readErr := os.ReadFile(queuePath)
						if readErr != nil {
							t.Fatalf("ReadFile(%s): %v", queuePath, readErr)
						}
						if string(got) != validSeedQueueJSON {
							t.Errorf("queue.json was modified despite FIFO lockfile: got %q", string(got))
						}
					}
				})
			}
		})
	}
}
