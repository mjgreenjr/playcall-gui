package core

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// NewToastSink is this system's desktop notifications.
func NewToastSink(r Runner) Sink { return WindowsToastSink{Runner: r} }

// createNoWindow is Windows' CREATE_NO_WINDOW process flag.
const createNoWindow = 0x08000000

// runCommand runs cmd without opening a console window (the GUI has none for a
// child to share), and adds what it wrote to stderr to a failure.
func runCommand(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	msg := []rune(strings.TrimSpace(stderr.String()))
	if err == nil || len(msg) == 0 {
		return err
	}
	return fmt.Errorf("%w: %s", err, string(msg[:min(len(msg), 500)]))
}
