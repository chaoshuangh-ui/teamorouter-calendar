package main

import (
	"testing"

	"github.com/golang-gui/goui/core/geometry"
)

// The refresh button shares the busy header strip with the tabs, lock and
// zoom controls. Pin down the hit geometry so a future layout tweak cannot
// silently make the new button unclickable.
func TestHeaderHitGeometry(t *testing.T) {
	w := &calendarWidget{scaleK: shrink}
	m := &appModel{widget: w}
	hit := func(x, y float32) int {
		return m.hitTest(geometry.Point{X: x * shrink, Y: y * shrink}, false)
	}
	cases := []struct {
		name string
		x, y float32
		want int
	}{
		{"refresh", refreshX, refreshY, hitRefresh},
		{"zoom out", zoomOutX, zoomY, hitZoomOut},
		{"zoom in", zoomInX, zoomY, hitZoomIn},
		{"zoom label", zoomLabelX + zoomLabelW/2, zoomLabelY + zoomLabelH/2, hitZoomReset},
		{"lock", lockX, lockY, hitLock},
		{"empty header", 100, 30, hitNone},
	}
	for _, c := range cases {
		if got := hit(c.x, c.y); got != c.want {
			t.Errorf("%s at (%.0f,%.0f) -> %d, want %d", c.name, c.x, c.y, got, c.want)
		}
	}
}
