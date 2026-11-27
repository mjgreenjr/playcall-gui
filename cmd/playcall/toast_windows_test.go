package main

import (
	"fmt"
	"strings"
	"testing"
)

// isWindowsToast is a run of the notification script through PowerShell.
func isWindowsToast(args []string) bool {
	return len(args) == 5 && args[0] == "powershell.exe" && args[1] == "-NoProfile" &&
		args[3] == "-Command" && strings.Contains(args[4], "ToastNotificationManager")
}

func TestTestNotifyToast(t *testing.T) {
	h := newHarness(t)
	if code := h.run(t, "test-notify"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(h.runner.calls) != 1 || !isWindowsToast(h.runner.calls[0]) {
		t.Errorf("ran %q", h.runner.calls)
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
	// The sink logs this only at DEBUG; test-notify must say so.
	want := "ERROR Failed to send notification: no notification program available (Windows notification: executable file not found)"
	if len(h.logs) != 1 || h.logs[0] != want {
		t.Errorf("log %q, want [%q]", h.logs, want)
	}
}

func TestFollowOnceSendsToasts(t *testing.T) {
	h := newHarness(t)
	code := h.run(t, "follow", "999", "--once", "--mock", fixtures+"playbyplay_multi_plays.json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr.String())
	}
	if len(h.runner.calls) != 1 || !isWindowsToast(h.runner.calls[0]) {
		t.Fatalf("ran %q", h.runner.calls)
	}
	if h.stdout.Len() != 0 {
		t.Errorf("toast run printed %q", h.stdout.String())
	}
}

func TestFollowOnceToastFailureLogs(t *testing.T) {
	h := newHarness(t)
	h.runner.err = fmt.Errorf("boom")
	h.run(t, "follow", "999", "--once", "--mock", fixtures+"playbyplay_multi_plays.json")
	if len(h.logs) == 0 || h.logs[0] != "ERROR Failed to send event" {
		t.Errorf("log %q", h.logs)
	}
}
