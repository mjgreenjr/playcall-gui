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

// Shows a combined notification (ToastBatch) through the real script, to see
// how Windows lays out its lines. Only when asked, like TestWindowsToastReal.
func TestWindowsToastRealCombined(t *testing.T) {
	if os.Getenv("PLAYCALL_TRY_TOAST") == "" {
		t.Skip("set PLAYCALL_TRY_TOAST=1 to show a real notification")
	}
	sink := WindowsToastSink{Runner: ExecRunner{}}
	var es []Event
	for _, body := range []string{"J.Smith jump shot (A.Jones assists)", "Foul on K.Lee", "R.Diaz defensive rebound",
		"T.Moore bad pass (R.Diaz steals)", "R.Diaz layup"} {
		es = append(es, Event{Title: "MICH 51 · 8:42 2nd · KSU 47", Body: body, Sport: "cbb", Possession: "home",
			Home: TeamScore{Abbr: "KSU", Score: "47"}, URL: "https://www.espn.com/"})
	}
	if err := sink.Send(context.Background(), CombineToasts(es)); err != nil {
		t.Fatal(err)
	}
}
