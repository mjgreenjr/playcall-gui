package main

import (
	"context"
	"errors"
)

// windowVisible is the router's Visible func on Windows. There is no check of
// the window's visibility yet, so it always fails and the router goes by
// window focus instead (see gameVisible).
func windowVisible(context.Context) (bool, error) {
	return false, errors.New("no window visibility check on Windows")
}
