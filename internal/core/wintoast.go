package core

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"log/slog"
	"strings"
)

// The Windows notification code is kept out of a _windows file so that it is
// compiled, and tested, on every system. NewToastSink picks it on Windows.

const (
	// powerShell is Windows PowerShell 5.1, which every supported Windows has.
	// The newer pwsh cannot load the notification types the script uses.
	powerShell = "powershell.exe"
	// windowsAppID is the name notifications are filed under. The script
	// registers it for the current user, since Windows does not show a
	// notification from an app it has never heard of.
	windowsAppID = "playcall"
)

// windowsToastScript shows one notification. Its only variable part is the
// notification's XML, in base64 at %s: play text comes from ESPN and must
// never be read as PowerShell, and base64 cannot leave the quotes around it.
// The statements are joined onto one line and use single quotes only, so the
// whole script passes through the command line as one argument unchanged.
var windowsToastScript = strings.Join([]string{
	`$ErrorActionPreference = 'Stop'`,
	`$key = 'HKCU:\Software\Classes\AppUserModelId\` + windowsAppID + `'`,
	`if (-not (Test-Path $key)) { New-Item -Path $key -Force | Out-Null; New-ItemProperty -Path $key -Name DisplayName -Value '` + windowsAppID + `' -PropertyType String | Out-Null }`,
	`[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null`,
	`[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null`,
	`$xml = New-Object Windows.Data.Xml.Dom.XmlDocument`,
	`$xml.LoadXml([System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('%s')))`,
	`$toast = New-Object Windows.UI.Notifications.ToastNotification $xml`,
	`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('` + windowsAppID + `').Show($toast)`,
}, "; ")

// winToast is the XML Windows reads a notification from.
type winToast struct {
	XMLName xml.Name `xml:"toast"`
	// With activation type "protocol", clicking opens Launch as an address.
	ActivationType string     `xml:"activationType,attr,omitempty"`
	Launch         string     `xml:"launch,attr,omitempty"`
	Binding        winBinding `xml:"visual>binding"`
	Audio          winAudio   `xml:"audio"`
}

type winBinding struct {
	Template string   `xml:"template,attr"`
	Text     []string `xml:"text"` // the title, then the body
}

type winAudio struct {
	Silent bool `xml:"silent,attr"`
}

// WindowsToastSink shows events as Windows notifications through PowerShell.
// They are silent, and clicking one opens the game page. Urgency makes no
// difference to them.
type WindowsToastSink struct {
	Runner Runner
}

// Args builds the arguments for powerShell.
func (WindowsToastSink) Args(e Event) ([]string, error) {
	t := winToast{
		Binding: winBinding{Template: "ToastGeneric", Text: []string{e.MarkedTitle(), toastBody(e)}},
		Audio:   winAudio{Silent: true},
	}
	// Only a web address is made clickable: Windows would start whatever
	// program is registered for any other kind.
	if strings.HasPrefix(e.URL, "https://") {
		t.ActivationType, t.Launch = "protocol", e.URL
	}
	doc, err := xml.Marshal(t)
	if err != nil {
		return nil, fmt.Errorf("notification XML: %w", err)
	}
	script := fmt.Sprintf(windowsToastScript, base64.StdEncoding.EncodeToString(doc))
	return []string{"-NoProfile", "-NonInteractive", "-Command", script}, nil
}

// Send shows e. Any failure to run the script wraps ErrNoNotifier, so that a
// system where notifications do not work keeps its plays in the window instead
// of retrying them forever (logged at DEBUG: a caller that can show the play
// another way says so once).
func (s WindowsToastSink) Send(ctx context.Context, e Event) error {
	args, err := s.Args(e)
	if err != nil {
		return err
	}
	run, cancel := context.WithTimeout(ctx, NotifTimeout)
	defer cancel()
	if err := s.Runner.Run(run, powerShell, args...); err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // shutting down, not a broken notifier
		}
		err = fmt.Errorf("%w (Windows notification: %v)", ErrNoNotifier, err)
		slog.Debug(err.Error())
		return err
	}
	slog.Debug("Sent notification: " + e.Title)
	return nil
}
