package main

import "testing"

func TestSparkline(t *testing.T) {
	if got := sparkline([]float64{0, 5, 10}, 5, 10); got != "  ▁▄█" {
		t.Errorf("got %q", got)
	}
	if got := sparkline([]float64{1, 2, 3, 4}, 2, 4); got != "▆█" {
		t.Errorf("newest values must win, got %q", got)
	}
	if got := sparkline([]float64{0, 0, 0}, 3, 0); got != "▁▁▁" {
		t.Errorf("flat series, got %q", got)
	}
	if sparkline(nil, 0, 1) != "" {
		t.Error("zero width must be empty")
	}
}
