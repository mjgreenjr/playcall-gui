package main

import "fyne.io/fyne/v2"

// setAppIcon does nothing on Windows: the icon is a resource in the .exe (see
// icon/icon.rc), which has a drawing for each size. Setting one here would
// replace it with a single scaled image.
func setAppIcon(fyne.App) {}
