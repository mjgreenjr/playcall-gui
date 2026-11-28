package main

import (
	"math"
	"testing"
)

func TestShownFraction(t *testing.T) {
	screen := []rect{{0, 0, 1920, 1080}}
	win := rect{100, 100, 500, 400} // 400 x 300
	for _, c := range []struct {
		name    string
		screens []rect
		above   []rect
		want    float64
	}{
		{"nothing above", screen, nil, 1},
		{"fully covered", screen, []rect{{0, 0, 1920, 1080}}, 0},
		{"left half covered", screen, []rect{{0, 0, 300, 1080}}, 0.5},
		{"a corner covered", screen, []rect{{300, 250, 900, 900}}, 0.75},
		{"a hole in the middle", screen, []rect{{200, 200, 400, 300}}, 1 - 200.0*100/(400*300)},
		{"overlapping windows count once", screen, []rect{{0, 0, 300, 1080}, {200, 0, 300, 1080}}, 0.5},
		{"two windows covering it together", screen, []rect{{0, 0, 300, 1080}, {300, 0, 1920, 1080}}, 0},
		{"elsewhere on the screen", screen, []rect{{1000, 0, 1920, 1080}}, 1},
		{"half off the screen", []rect{{0, 0, 300, 1080}}, nil, 0.5},
		{"across two monitors", []rect{{0, 0, 300, 1080}, {300, 0, 2000, 1080}}, nil, 1},
		{"in the gap between monitors", []rect{{0, 0, 300, 250}, {300, 0, 2000, 1080}}, nil, 1 - 200.0*150/(400*300)},
		{"no screens", nil, nil, 0},
	} {
		if got := shownFraction(win, c.screens, c.above); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if got := shownFraction(rect{5, 5, 5, 9}, screen, nil); got != 0 {
		t.Errorf("empty window: %v", got)
	}
}

func TestSubtractRectKeepsAreasExact(t *testing.T) {
	r := []rect{{0, 0, 10, 10}}
	parts := subtractRect(r, rect{3, 3, 6, 6})
	var area int64
	for i, p := range parts {
		area += p.area()
		for _, q := range parts[i+1:] {
			if !p.intersect(q).empty() {
				t.Errorf("%v and %v overlap", p, q)
			}
		}
	}
	if area != 100-9 {
		t.Errorf("area %d, want 91", area)
	}
}
