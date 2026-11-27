//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestTestNotifyToast(t *testing.T) {
	h := newHarness(t)
	if code := h.run(t, "test-notify"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := [][]string{{"omarchy-notification-send", "-u", "low", "-t", "15000", "Test", "playcall is working",
		"--exec", "xdg-open", "https://www.espn.com/nfl/game/_/gameId/999999999"}}
	if !reflect.DeepEqual(h.runner.calls, want) {
		t.Errorf("ran %q, want %q", h.runner.calls, want)
	}
	if h.stdout.Len() != 0 {
		t.Errorf("stdout %q", h.stdout.String())
	}
}

func TestTestNotifyFailureStillExitsZero(t *testing.T) {
	h := newHarness(t)
	h.runner.err = fmt.Errorf("executable file not found")
	if code := h.run(t, "test-notify"); code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	if want := []string{"ERROR Failed to send notification: executable file not found"}; !reflect.DeepEqual(h.logs, want) {
		t.Errorf("log %q, want %q", h.logs, want)
	}
}

// With no notification program at all the sink logs only at DEBUG, so
// test-notify reports it, once.
func TestTestNotifyNothingInstalledIsAnError(t *testing.T) {
	h := newHarness(t)
	h.runner.err = exec.ErrNotFound
	if code := h.run(t, "test-notify"); code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	if len(h.logs) != 1 || !strings.HasPrefix(h.logs[0], "ERROR Failed to send notification: no notification program available") {
		t.Errorf("log %q", h.logs)
	}
}

func TestFollowOnceSendsToasts(t *testing.T) {
	h := newHarness(t)
	code := h.run(t, "follow", "999", "--once", "--mock", fixtures+"playbyplay_multi_plays.json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 || h.runner.calls[0][0] != "omarchy-notification-send" {
		t.Fatalf("ran %q", h.runner.calls)
	}
	args := h.runner.calls[0]
	if n := len(args); args[n-3] != "--exec" || args[n-2] != "xdg-open" {
		t.Errorf("--exec is not last: %q", args)
	}
	if h.stdout.Len() != 0 {
		t.Errorf("toast run printed %q", h.stdout.String())
	}
}

func TestFollowOnceToastFailureLogs(t *testing.T) {
	h := newHarness(t)
	h.runner.err = fmt.Errorf("boom")
	h.run(t, "follow", "999", "--once", "--mock", fixtures+"playbyplay_multi_plays.json")
	// The poller then logs that the event was not delivered.
	if len(h.logs) == 0 || h.logs[0] != "ERROR Failed to send notification: boom" {
		t.Errorf("log %q", h.logs)
	}
}
