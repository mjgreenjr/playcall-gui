//go:build !windows

package core

import "os/exec"

// NewToastSink is this system's desktop notifications.
func NewToastSink(r Runner) Sink { return ToastSink{Runner: r} }

func runCommand(cmd *exec.Cmd) error { return cmd.Run() }
