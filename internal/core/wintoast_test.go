package core

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

var toastPayload = regexp.MustCompile(`FromBase64String\('([A-Za-z0-9+/=]*)'\)`)

// sentToast runs e through the sink and returns the script with its payload
// removed, and the notification the payload decodes to.
func sentToast(t *testing.T, e Event) (string, winToast) {
	t.Helper()
	r := &recordRunner{}
	if err := (WindowsToastSink{Runner: r}).Send(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if r.name != "powershell.exe" || len(r.args) != 4 || r.args[2] != "-Command" {
		t.Fatalf("ran %s %q", r.name, r.args)
	}
	if got := time.Until(r.deadline); got <= 0 || got > 30*time.Second {
		t.Errorf("timeout is %v, want at most 30s", got)
	}
	script := r.args[3]
	m := toastPayload.FindStringSubmatch(script)
	if m == nil {
		t.Fatalf("no payload in %q", script)
	}
	doc, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatal(err)
	}
	var got winToast
	if err := xml.Unmarshal(doc, &got); err != nil {
		t.Fatalf("payload is not XML: %v\n%s", err, doc)
	}
	return strings.Replace(script, m[1], "", 1), got
}

func TestWindowsToast(t *testing.T) {
	url := "https://www.espn.com/nfl/game/_/gameId/401872925"
	script, got := sentToast(t, Event{Sport: "nfl", Title: "ATL 14 · 0:48 1st · NO 0", Body: "Rush for 3 yards",
		Possession: "away", URL: url, Urgent: true})
	want := []string{"🏈 ATL 14 · 0:48 1st · NO 0", "Rush for 3 yards"}
	if len(got.Binding.Text) != 2 || got.Binding.Text[0] != want[0] || got.Binding.Text[1] != want[1] {
		t.Errorf("text %q, want %q", got.Binding.Text, want)
	}
	if got.ActivationType != "protocol" || got.Launch != url {
		t.Errorf("click opens %q (%q), want %q", got.Launch, got.ActivationType, url)
	}
	if !got.Audio.Silent {
		t.Error("the notification makes a sound")
	}
	// A double quote would be split or lost on the way through the command line.
	if strings.Contains(script, `"`) || strings.Contains(script, "\n") {
		t.Errorf("script has a double quote or a newline: %q", script)
	}
}

// Whatever ESPN puts in a play, it only reaches the encoded payload: the
// script PowerShell reads is the same for every play.
func TestWindowsToastTextIsNeverScript(t *testing.T) {
	plain, _ := sentToast(t, Event{Title: "t", Body: "b"})
	title := `A "quoted" name's $(Get-Date) ` + "`n; </text><text>& more"
	body := `'); Get-Process; ('` + "\n$env:USERNAME \\"
	script, got := sentToast(t, Event{Title: title, Body: body, URL: "https://example.com/?a=1&b='\""})
	if script != plain {
		t.Errorf("the script changed with the text:\n%q\n%q", plain, script)
	}
	if len(got.Binding.Text) != 2 || got.Binding.Text[0] != title || got.Binding.Text[1] != body {
		t.Errorf("text %q, want %q and %q", got.Binding.Text, title, body)
	}
	if got.Launch != "https://example.com/?a=1&b='\"" {
		t.Errorf("launch %q", got.Launch)
	}
}

func TestWindowsToastBodyAndBatter(t *testing.T) {
	_, got := sentToast(t, Event{Title: "t", Body: "Ball 2", Batter: "Sam Antonacci"})
	if got.Binding.Text[1] != "Ball 2 · Sam Antonacci" {
		t.Errorf("body %q", got.Binding.Text[1])
	}
	_, got = sentToast(t, Event{Title: "t", Body: "plain", Display: "with teams"})
	if got.Binding.Text[1] != "with teams" {
		t.Errorf("body %q, want the display text", got.Binding.Text[1])
	}
}

func TestWindowsToastOnlyWebAddressesAreClickable(t *testing.T) {
	for _, url := range []string{"", "file:///c:/x.exe", "calculator:", "http://example.com"} {
		_, got := sentToast(t, Event{Title: "t", URL: url})
		if got.Launch != "" || got.ActivationType != "" {
			t.Errorf("%q: clickable as %q", url, got.Launch)
		}
	}
}

func TestWindowsToastFailureMeansNoNotifier(t *testing.T) {
	boom := errors.New("exit status 1")
	err := WindowsToastSink{Runner: &recordRunner{err: boom}}.Send(context.Background(), Event{Title: "t"})
	if !errors.Is(err, ErrNoNotifier) {
		t.Errorf("err = %v, want ErrNoNotifier", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = WindowsToastSink{Runner: &recordRunner{err: boom}}.Send(ctx, Event{Title: "t"})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNoNotifier) {
		t.Errorf("cancelled: err = %v, want context.Canceled", err)
	}
}
