package main

// The arithmetic of the Windows visibility check (visible_windows.go), kept
// free of system calls so it is tested on every system.

// minShown is how much of the window must be on screen and uncovered for it
// to count as seen: less than half, and plays go to notifications.
const minShown = 0.5

// rect is a screen rectangle in pixels, right and bottom exclusive. Its layout
// is Windows' RECT, so the system calls can fill it directly.
type rect struct {
	Left, Top, Right, Bottom int32
}

func (r rect) empty() bool { return r.Right <= r.Left || r.Bottom <= r.Top }

func (r rect) area() int64 {
	if r.empty() {
		return 0
	}
	return int64(r.Right-r.Left) * int64(r.Bottom-r.Top)
}

func (r rect) intersect(o rect) rect {
	return rect{max(r.Left, o.Left), max(r.Top, o.Top), min(r.Right, o.Right), min(r.Bottom, o.Bottom)}
}

// subtractRect is the parts of rs (which do not overlap) outside cut, again as
// rectangles that do not overlap.
func subtractRect(rs []rect, cut rect) []rect {
	var out []rect
	for _, r := range rs {
		in := r.intersect(cut)
		if in.empty() {
			out = append(out, r)
			continue
		}
		if in.Top > r.Top { // the band above the cut
			out = append(out, rect{r.Left, r.Top, r.Right, in.Top})
		}
		if in.Bottom < r.Bottom { // the band below it
			out = append(out, rect{r.Left, in.Bottom, r.Right, r.Bottom})
		}
		if in.Left > r.Left { // left of it, between the bands
			out = append(out, rect{r.Left, in.Top, in.Left, in.Bottom})
		}
		if in.Right < r.Right { // right of it
			out = append(out, rect{in.Right, in.Top, r.Right, in.Bottom})
		}
	}
	return out
}

// shownFraction is the share of win (0 to 1) that is on one of the screens
// (monitors, which do not overlap) and under none of the windows above it.
func shownFraction(win rect, screens, above []rect) float64 {
	total := win.area()
	if total == 0 {
		return 0
	}
	var parts []rect
	for _, s := range screens {
		if in := win.intersect(s); !in.empty() {
			parts = append(parts, in)
		}
	}
	for _, a := range above {
		if len(parts) == 0 {
			break
		}
		parts = subtractRect(parts, a)
	}
	var shown int64
	for _, p := range parts {
		shown += p.area()
	}
	return float64(shown) / float64(total)
}
