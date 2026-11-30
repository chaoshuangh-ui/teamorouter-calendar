package main

import (
	"image/color"
	"testing"
)

func rgba(c color.Color) (int, int, int) {
	r, g, b, _ := c.RGBA()
	return int(r >> 8), int(g >> 8), int(b >> 8)
}

func TestQuotaColorRamp(t *testing.T) {
	tests := []struct {
		name       string
		frac       float64
		wantRed    bool
		wantGreen  bool
		wantYellow bool
	}{
		{"empty", 0, true, false, false},
		{"low", 0.2, true, false, false},
		{"middle", 0.5, false, false, true},
		{"high", 0.8, false, true, false},
		{"full", 1, false, true, false},
		{"clamped above", 1.5, false, true, false},
		{"clamped below", -1, true, false, false},
	}
	for _, tt := range tests {
		r, g, b := rgba(quotaColor(tt.frac))
		red := r > g+25
		green := g > r+25
		yellow := r > 180 && g > 140 && b < 120
		if tt.wantRed && !red {
			t.Errorf("%s: got (%d,%d,%b), want red", tt.name, r, g, b)
		}
		if tt.wantGreen && !green {
			t.Errorf("%s: got (%d,%d,%b), want green", tt.name, r, g, b)
		}
		if tt.wantYellow && !yellow {
			t.Errorf("%s: got (%d,%d,%b), want yellow", tt.name, r, g, b)
		}
		t.Logf("%s frac=%.2f => (%d,%d,%d)", tt.name, tt.frac, r, g, b)
	}
}

func TestMoneyColor(t *testing.T) {
	tests := []struct {
		s         string
		wantRed   bool
		wantGreen bool
		wantGrey  bool
	}{
		{"$0.5000", true, false, false},
		{"$10.0000", false, false, false},
		{"$30.0000", false, true, false},
		{"N/A", false, false, true},
		{"", false, false, true},
	}
	for _, tt := range tests {
		r, g, b := rgba(moneyColor(tt.s))
		red := r > g+25
		green := g > r+25
		mx, mn := r, g
		if g > mx {
			mx = g
		}
		if b > mx {
			mx = b
		}
		if g < mn {
			mn = g
		}
		if b < mn {
			mn = b
		}
		grey := mx-mn < 40
		if tt.wantRed && !red {
			t.Errorf("%s: got (%d,%d,%d), want red", tt.s, r, g, b)
		}
		if tt.wantGreen && !green {
			t.Errorf("%s: got (%d,%d,%d), want green", tt.s, r, g, b)
		}
		if tt.wantGrey && !grey {
			t.Errorf("%s: got (%d,%d,%d), want neutral grey", tt.s, r, g, b)
		}
		t.Logf("%-10s => (%d,%d,%d)", tt.s, r, g, b)
	}
}
