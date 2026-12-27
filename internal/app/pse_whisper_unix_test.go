//go:build unix

package app

import (
	"bufio"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestWhisperCancellationStopsChild(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 10 & echo ready; wait")
	whisperProcessGroup(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(pipe)
	if !scanner.Scan() {
		t.Fatal("worker did not start")
	}
	cancel()
	closed := make(chan struct{})
	go func() {
		for scanner.Scan() {
		}
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Error("child retained the output pipe")
	}
	if err = cmd.Wait(); err == nil {
		t.Fatal("expected cancelled process")
	}
}
