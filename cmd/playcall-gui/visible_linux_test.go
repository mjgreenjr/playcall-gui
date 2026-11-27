package main

import (
	"context"
	"errors"
	"testing"
)

func TestHyprVisible(t *testing.T) {
	clients := `[{"pid":1,"mapped":true,"hidden":false,"workspace":{"id":2,"name":"2"}},
{"pid":7,"mapped":true,"hidden":false,"workspace":{"id":3,"name":"3"}}]`
	monitors := `[{"activeWorkspace":{"id":1}},{"activeWorkspace":{"id":3}}]`
	run := func(c, m string) hyprOutput {
		return func(_ context.Context, args ...string) ([]byte, error) {
			if args[0] == "clients" {
				return []byte(c), nil
			}
			return []byte(m), nil
		}
	}
	ctx := context.Background()
	if v, err := hyprVisible(ctx, run(clients, monitors), 7); err != nil || !v {
		t.Errorf("active workspace: got %v, %v", v, err)
	}
	if v, err := hyprVisible(ctx, run(clients, monitors), 1); err != nil || v {
		t.Errorf("inactive workspace: got %v, %v", v, err)
	}
	if _, err := hyprVisible(ctx, run(clients, monitors), 99); err == nil {
		t.Error("unknown pid should be an error")
	}
	for name, c := range map[string]string{
		"unmapped": `[{"pid":7,"mapped":false,"hidden":false,"workspace":{"id":3,"name":"3"}}]`,
		"hidden":   `[{"pid":7,"mapped":true,"hidden":true,"workspace":{"id":3,"name":"3"}}]`,
		"special":  `[{"pid":7,"mapped":true,"hidden":false,"workspace":{"id":-98,"name":"special:scratch"}}]`,
	} {
		if v, err := hyprVisible(ctx, run(c, `[{"activeWorkspace":{"id":3}},{"activeWorkspace":{"id":-98}}]`), 7); err != nil || v {
			t.Errorf("%s: got %v, %v", name, v, err)
		}
	}
	bad := func(context.Context, ...string) ([]byte, error) { return nil, errors.New("no hyprctl") }
	if _, err := hyprVisible(ctx, bad, 7); err == nil {
		t.Error("missing hyprctl should be an error")
	}
}
