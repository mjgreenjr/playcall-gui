package core

import (
	"context"
	"os"
	"testing"
)

// Runs the real script, to find out whether PowerShell accepts it. Only when
// asked: it registers playcall for the current user and shows a notification.
func TestWindowsToastReal(t *testing.T) {
	if os.Getenv("PLAYCALL_TRY_TOAST") == "" {
		t.Skip("set PLAYCALL_TRY_TOAST=1 to show a real notification")
	}
	args, err := WindowsToastSink{}.Args(Event{Title: `Test "quoted" $(title)`, Body: "playcall is working",
		URL: "https://www.espn.com/"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), NotifTimeout)
	defer cancel()
	if err := (ExecRunner{}).Run(ctx, powerShell, args...); err != nil {
		t.Fatal(err)
	}
}
