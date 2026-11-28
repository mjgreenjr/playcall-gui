//go:build !windows

package main

import "playcall/internal/core"

// newToastSink is the GUI's notifications: one per play.
func newToastSink(r core.Runner) core.Sink { return core.NewToastSink(r) }
