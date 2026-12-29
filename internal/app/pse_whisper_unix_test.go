//go:build unix

package app

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestWhisperWorkerSourceInterruptionDuringPlayback(t *testing.T) {
	source, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := whisperAttempts{}
	for _, status := range []string{"75", "1"} {
		err := done.attempt(t.Context(), source, nil, "release",
			func(context.Context) bool { return true },
			func(worker context.Context) error {
				return exec.CommandContext(worker, "sh", "-c", "exit "+status).Run()
			})
		wantRetry := status == "75"
		if err == nil || source.Err() != nil || done["release"].IsZero() != wantRetry || errors.Is(err, errWhisperInterrupted) != wantRetry {
			t.Fatalf("unexpected cooldown on worker exit %s: %v, %v", status, err, done)
		}
	}
}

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
