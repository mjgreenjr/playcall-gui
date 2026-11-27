package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed icon/icon.png
var iconPNG []byte

// setAppIcon gives the app's windows their icon. It shows under X11; Wayland
// takes a window's icon from a desktop entry, not from the program.
func setAppIcon(a fyne.App) {
	a.SetIcon(fyne.NewStaticResource("icon.png", iconPNG))
}
