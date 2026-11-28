package main

import "playcall/internal/core"

// newToastSink is the GUI's notifications. Windows shows one banner at a time
// and queues the rest, so each poll's routine plays become one notification.
func newToastSink(r core.Runner) core.Sink {
	return &core.ToastBatch{Sink: core.NewToastSink(r)}
}
